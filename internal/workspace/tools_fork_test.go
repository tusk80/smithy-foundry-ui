package workspace_test

import (
	"context"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
	"github.com/tusk80/smithy-foundry-ui/internal/forktest"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

func tokenBalance(t *testing.T, ctx context.Context, ws *workspace.Workspace, token, holder common.Address) string {
	t.Helper()
	b, err := evm.CallBig(ctx, ws.Node(), token, "balanceOf", holder)
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// The fork tools: balances, storage, code and the clock, each undoable.
func TestForkTools(t *testing.T) {
	ws, ctx := open(t)
	who := common.HexToAddress("0x00000000000000000000000000000000000Be11a")

	t.Run("native balance", func(t *testing.T) {
		ch, err := ws.SetBalance(ctx, who, common.Address{}, "12.5")
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s %v", ch.Label, ch.Lines)
		if b, _ := ws.Node().Client.BalanceAt(ctx, who, nil); b.Cmp(new(big.Int).Mul(big.NewInt(125), big.NewInt(1e17))) != 0 {
			t.Errorf("balance %s", b)
		}
	})

	// Real BSC tokens with different layouts: a plain BEP-20 (USDT), a proxy (USDC) and CAKE,
	// and a fixture token deployed on the fork.
	fixture := forktest.Launch(t, ctx, ws.Node(), ws.Fork.Chain, "CleanToken")
	for name, token := range map[string]common.Address{
		"USDT":    common.HexToAddress("0x55d398326f99059fF775485246999027B3197955"),
		"USDC":    common.HexToAddress("0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d"),
		"CAKE":    common.HexToAddress("0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82"),
		"fixture": fixture,
	} {
		t.Run(name+" balance", func(t *testing.T) {
			ch, err := ws.SetBalance(ctx, who, token, "1,234.5")
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%s %v", ch.Label, ch.Lines)
			if got := tokenBalance(t, ctx, ws, token, who); got != "1234500000000000000000" {
				t.Errorf("balance %s", got)
			}
			if len(ch.Lines) < 2 || !strings.Contains(ch.Lines[1], "slot 0x") {
				t.Errorf("the change should name the slot written: %v", ch.Lines)
			}
		})
	}

	t.Run("storage edits show in the contract panel", func(t *testing.T) {
		vaultABI, _ := forktest.Artifact(t, "Vault")
		vault := forktest.Deploy(t, ctx, ws.Node(), "Vault")
		stranger := common.HexToAddress("0x000000000000000000000000000000000000beef")
		if _, err := ws.WriteSlot(ctx, vault, common.Hash{}, common.BytesToHash(stranger.Bytes())); err != nil {
			t.Fatal(err)
		}
		info, err := ws.Load(ctx, vault, contract.LoadOptions{PastedABI: vaultABI})
		if err != nil {
			t.Fatal(err)
		}
		if !strings.EqualFold(info.Owner, stranger.Hex()) {
			t.Errorf("owner after writing slot 0: %s", info.Owner)
		}
		// deposits[who] lives at keccak(who . 3)
		slot := evm.MappingSlot(common.BytesToHash(who.Bytes()), common.BigToHash(big.NewInt(3)))
		if _, err := ws.WriteSlot(ctx, vault, slot, common.BigToHash(big.NewInt(7))); err != nil {
			t.Fatal(err)
		}
		sel := fn(t, info, "deposits").Selector
		r, err := ws.Read(ctx, contract.Request{Address: vault.Hex(), Selector: sel, Args: args(who.Hex()), From: who.Hex()})
		if err != nil || !r.OK || r.Outputs[0].Value != "7" {
			t.Errorf("deposits(who) after the write: %+v %v", r, err)
		}
		w, err := ws.ReadSlot(ctx, vault, slot)
		if err != nil || w.Number != "7" {
			t.Errorf("read the slot back: %+v %v", w, err)
		}
	})

	t.Run("code", func(t *testing.T) {
		empty := common.HexToAddress("0x000000000000000000000000000000000000C0De")
		if _, err := ws.SetCode(ctx, empty, fixture, nil); err != nil {
			t.Fatal(err)
		}
		got, _ := ws.Node().Client.CodeAt(ctx, empty, nil)
		want, _ := ws.Node().Client.CodeAt(ctx, fixture, nil)
		if len(got) == 0 || string(got) != string(want) {
			t.Errorf("copied %d bytes, want %d", len(got), len(want))
		}
		if _, err := ws.Undo(ctx); err != nil {
			t.Fatal(err)
		}
		if got, _ := ws.Node().Client.CodeAt(ctx, empty, nil); len(got) != 0 {
			t.Errorf("undo left %d bytes of code", len(got))
		}
	})

	t.Run("blocks and the clock", func(t *testing.T) {
		h0, _ := ws.Node().Client.HeaderByNumber(ctx, nil)
		if _, err := ws.Mine(ctx, 10, 12); err != nil {
			t.Fatal(err)
		}
		h1, _ := ws.Node().Client.HeaderByNumber(ctx, nil)
		if h1.Number.Uint64() != h0.Number.Uint64()+10 || h1.Time < h0.Time+120 {
			t.Errorf("mined to block %d at %d, from %d at %d", h1.Number, h1.Time, h0.Number, h0.Time)
		}
		at := time.Unix(int64(h1.Time), 0).Add(48 * time.Hour)
		if _, err := ws.SetTime(ctx, at); err != nil {
			t.Fatal(err)
		}
		h2, _ := ws.Node().Client.HeaderByNumber(ctx, nil)
		if int64(h2.Time) != at.Unix() {
			t.Errorf("the clock is at %d, want %d", h2.Time, at.Unix())
		}
		if _, err := ws.SetTime(ctx, at.Add(-time.Hour)); err == nil {
			t.Error("the clock moved backwards")
		}
	})

	t.Run("a failed tool changes nothing", func(t *testing.T) {
		before := len(ws.History())
		if _, err := ws.SetBalance(ctx, who, common.HexToAddress("0x000000000000000000000000000000000000dEaD"), "1"); err == nil {
			t.Error("a balance on an address that is no token was set")
		}
		if len(ws.History()) != before {
			t.Error("a failed tool joined the history")
		}
	})
}

// A saved state loads back to the same balances, and loading it can be undone.
func TestStateFile(t *testing.T) {
	ws, ctx := open(t)
	usdt := common.HexToAddress("0x55d398326f99059fF775485246999027B3197955")
	who := common.HexToAddress("0x00000000000000000000000000000000000Be11a")
	if _, err := ws.SetBalance(ctx, who, usdt, "1000"); err != nil {
		t.Fatal(err)
	}
	if _, err := ws.SetBalance(ctx, who, common.Address{}, "3"); err != nil {
		t.Fatal(err)
	}
	saved, err := ws.DumpState(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("state file: %d bytes", len(saved))
	ws.SetBalance(ctx, who, usdt, "5")
	ws.SetBalance(ctx, who, common.Address{}, "0")

	ch, err := ws.LoadState(ctx, saved, "smithy-bsc.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%s %v", ch.Label, ch.Lines)
	if got := tokenBalance(t, ctx, ws, usdt, who); got != "1000000000000000000000" {
		t.Errorf("USDT after loading: %s", got)
	}
	if b, _ := ws.Node().Client.BalanceAt(ctx, who, nil); b.Cmp(evm.Ether(3)) != 0 {
		t.Errorf("BNB after loading: %s", b)
	}
	if _, err := ws.Undo(ctx); err != nil {
		t.Fatal(err)
	}
	if got := tokenBalance(t, ctx, ws, usdt, who); got != "5000000000000000000" {
		t.Errorf("USDT after undoing the load: %s", got)
	}
	if _, err := ws.LoadState(ctx, []byte(`{"not":"a state"}`), "x.json"); err == nil {
		t.Error("a JSON file without accounts loaded")
	}
}

// The block list shows what the lab did on the fork, newest first.
func TestBlockList(t *testing.T) {
	ws, ctx := open(t)
	token(t, ctx, ws, "CleanToken")
	run(t, ctx, ws, "buy 0.1, transfer 10%, wait 1h")
	b, err := ws.ListBlocks(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if b.Head <= b.Start || len(b.Blocks) == 0 {
		t.Fatalf("blocks %+v", b)
	}
	newest := b.Blocks[0].Txs[0]
	t.Logf("%d blocks with transactions in %d read; newest: %s -> %s %s", len(b.Blocks), b.Scanned, newest.FromName, newest.ToName, newest.Function)
	if newest.FromName != "your wallet" || newest.ToName != "the token" || newest.Function != "transfer(address,uint256)" || !newest.OK {
		t.Errorf("the newest transaction should be the lab's transfer: %+v", newest)
	}
	for i := 1; i < len(b.Blocks); i++ {
		if b.Blocks[i].Number >= b.Blocks[i-1].Number {
			t.Errorf("blocks are not newest first")
		}
	}
}
