package workspace_test

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
	"github.com/tusk80/smithy-foundry-ui/internal/forktest"
	"github.com/tusk80/smithy-foundry-ui/internal/lab"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

// offlineBook is a Book that never leaves the machine: Sourcify answers "not verified" and only
// the built-in signatures name selectors, so tests behave the same with or without internet.
func offlineBook(t *testing.T) *contract.Book {
	srv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(srv.Close)
	b := contract.NewBook()
	b.Sources.SourcifyURL = srv.URL
	b.Sigs.Offline = true
	return b
}

func open(t *testing.T) (*workspace.Workspace, context.Context) {
	node, c, _ := forktest.Fork(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	ws, err := workspace.Attach(ctx, node, c, "test", offlineBook(t))
	if err != nil {
		t.Fatal(err)
	}
	return ws, ctx
}

func run(t *testing.T, ctx context.Context, ws *workspace.Workspace, line string) []lab.Result {
	t.Helper()
	out, err := ws.Steps(ctx, line)
	if err != nil {
		t.Fatalf("%s: %v", line, err)
	}
	for _, r := range out {
		t.Logf("%-40s ok=%v reverted=%v tax=%v got=%s why=%s err=%s note=%s", r.Step, r.OK, r.Reverted, pct(r.TaxPct), r.Got, r.Why, r.Error, r.Note)
	}
	return out
}

func pct(p *float64) string {
	if p == nil {
		return "-"
	}
	return big.NewFloat(*p).Text('f', 2)
}

func near(t *testing.T, r lab.Result, want float64) {
	t.Helper()
	if r.TaxPct == nil || *r.TaxPct < want-1 || *r.TaxPct > want+1 {
		t.Errorf("%s: tax %s, want about %.0f%%", r.Step, pct(r.TaxPct), want)
	}
}

func token(t *testing.T, ctx context.Context, ws *workspace.Workspace, name string) common.Address {
	t.Helper()
	addr := forktest.Launch(t, ctx, ws.Node(), ws.Fork.Chain, name)
	if _, err := ws.OpenToken(ctx, addr, common.Address{}); err != nil {
		t.Fatal(err)
	}
	return addr
}

// The trade lab on the fixture tokens: each must show what it is built to do.
func TestLab(t *testing.T) {
	ws, ctx := open(t)

	t.Run("clean", func(t *testing.T) {
		token(t, ctx, ws, "CleanToken")
		out := run(t, ctx, ws, "buy 0.1, sell 40%, sell all")
		for _, r := range out {
			if !r.OK {
				t.Errorf("%s did not go through: %s %s", r.Step, r.Why, r.Error)
			}
			near(t, r, 0)
		}
		if out[2].Held != "0" {
			t.Errorf("after sell all the wallet holds %s", out[2].Held)
		}
	})

	t.Run("tax", func(t *testing.T) {
		token(t, ctx, ws, "TaxToken")
		out := run(t, ctx, ws, "buy 0.1, sell 50%")
		near(t, out[0], 5)
		near(t, out[1], 10)
		taxed := false
		for _, m := range out[1].Moves {
			taxed = taxed || strings.EqualFold(m.ToAddr, "0x000000000000000000000000000000000000Fee5")
		}
		if !taxed {
			t.Errorf("the sell's transfers do not show the tax wallet: %+v", out[1].Moves)
		}
	})

	t.Run("honeypot", func(t *testing.T) {
		token(t, ctx, ws, "HoneypotToken")
		out := run(t, ctx, ws, "buy 0.1, sell 40%, transfer 10%")
		if !out[0].OK {
			t.Errorf("the buy should work: %s", out[0].Why)
		}
		if !out[1].Reverted || !strings.Contains(out[1].Why, "the token") || !strings.Contains(out[1].Why, "paused") {
			t.Errorf("the sell should revert in the token with its reason, got reverted=%v why=%q", out[1].Reverted, out[1].Why)
		}
		if !out[2].OK {
			t.Errorf("a wallet-to-wallet transfer should work: %s %s", out[2].Why, out[2].Error)
		}
	})

	t.Run("fee switch and undo", func(t *testing.T) {
		token(t, ctx, ws, "FeeSwitchToken")
		start := len(ws.History())
		out := run(t, ctx, ws, "buy 0.1, sell 10%")
		near(t, out[1], 0)
		held := out[1].Held
		out = run(t, ctx, ws, "as owner call setSellFee(uint256) 100, sell all")
		if !out[0].OK {
			t.Fatalf("the owner call failed: %s %s", out[0].Why, out[0].Error)
		}
		if !out[1].Reverted || !strings.Contains(out[1].Note, "pool received none") {
			t.Errorf("selling into a 100%% fee should revert with the pool note, got ok=%v note=%q", out[1].OK, out[1].Note)
		}
		out = run(t, ctx, ws, "undo, undo")
		if out[1].Held != held || len(ws.History()) != start+2 {
			t.Errorf("undo should go back to %s held after 2 steps, got %s after %d", held, out[1].Held, len(ws.History())-start)
		}
		if out = run(t, ctx, ws, "sell all"); !out[0].OK {
			t.Errorf("after undoing the fee switch the sale should work: %s", out[0].Why)
		}
	})

	t.Run("wait moves the clock", func(t *testing.T) {
		token(t, ctx, ws, "CleanToken")
		before, _ := ws.Node().Client.HeaderByNumber(ctx, nil)
		run(t, ctx, ws, "wait 1d")
		after, _ := ws.Node().Client.HeaderByNumber(ctx, nil)
		if d := int64(after.Time) - int64(before.Time); d < 86400 || d > 86400+120 {
			t.Errorf("the clock moved %ds, want about a day", d)
		}
	})
}

// The lab on CAKE's real PancakeSwap V3 pools: the one paired with WBNB, and one paired with USDT
// that trades through the WBNB/USDT pool.
func TestV3Pools(t *testing.T) {
	ws, ctx := open(t)
	cake := common.HexToAddress("0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82")
	s, err := ws.OpenToken(ctx, cake, common.Address{})
	if err != nil {
		t.Fatal(err)
	}
	pools := s.Info.Pools
	for _, paired := range []string{"WBNB", "USDT"} {
		i := slices.IndexFunc(pools, func(p lab.PoolInfo) bool { return p.DEX == "PancakeSwap V3" && p.Paired == paired })
		if i < 0 {
			t.Errorf("CAKE has no PancakeSwap V3 pool paired with %s: %+v", paired, pools)
			continue
		}
		t.Run(paired, func(t *testing.T) {
			s, err := ws.OpenToken(ctx, cake, common.HexToAddress(pools[i].Address))
			if err != nil {
				t.Fatal(err)
			}
			if s.Info.Fee == "" || (paired == "USDT") != (s.Info.Via == "USDT") {
				t.Errorf("fee %q via %q", s.Info.Fee, s.Info.Via)
			}
			out := run(t, ctx, ws, "buy 0.1, sell 50%, sell all")
			for _, r := range out {
				if !r.OK {
					t.Errorf("%s did not go through: %s %s", r.Step, r.Why, r.Error)
				}
				near(t, r, 0)
			}
			if out[2].Held != "0" {
				t.Errorf("after sell all the wallet holds %s", out[2].Held)
			}
			if !slices.ContainsFunc(out[0].Moves, func(m evm.Move) bool { return m.From == "the pool" && m.To == "your wallet" }) {
				t.Errorf("the buy should show the pool paying the wallet: %+v", out[0].Moves)
			}
		})
	}
}

// Which pool the lab picks, and trades on fixture tokens in V3 pools and through a stablecoin.
func TestRoutes(t *testing.T) {
	ws, ctx := open(t)
	c := ws.Fork.Chain
	opened := func(t *testing.T, token common.Address, dex, fee, via string) {
		t.Helper()
		if _, err := ws.OpenToken(ctx, token, common.Address{}); err != nil {
			t.Fatal(err)
		}
		info := ws.Lab().Info
		for _, p := range info.Pools {
			t.Logf("  %s %s %s paired with %s, %s BNB deep", p.Address, p.DEX, p.Fee, p.Paired, p.Depth)
		}
		if info.DEX != dex || info.Fee != fee || info.Via != via {
			t.Errorf("the lab trades on %s %s via %q, want %s %s via %q", info.DEX, info.Fee, info.Via, dex, fee, via)
		}
	}

	t.Run("V3 only", func(t *testing.T) {
		token, _ := forktest.LaunchV3(t, ctx, ws.Node(), c, "CleanToken", 10, 2500)
		opened(t, token, "PancakeSwap V3", "0.25%", "")
		out := run(t, ctx, ws, "buy 0.1, sell 40%, sell all")
		for _, r := range out {
			if !r.OK {
				t.Errorf("%s did not go through: %s %s", r.Step, r.Why, r.Error)
			}
			near(t, r, 0)
		}
		if out[2].Held != "0" {
			t.Errorf("after sell all the wallet holds %s", out[2].Held)
		}
	})

	t.Run("V3 refuses a taxed sale", func(t *testing.T) {
		token, _ := forktest.LaunchV3(t, ctx, ws.Node(), c, "TaxToken", 10, 10000)
		opened(t, token, "PancakeSwap V3", "1%", "")
		out := run(t, ctx, ws, "buy 0.1, sell 50%, transfer 10%")
		near(t, out[0], 5)
		if !out[1].Reverted || !strings.Contains(out[1].Why, `"IIA"`) || !strings.Contains(out[1].Note, "V3 pools never accept") {
			t.Errorf("a taxed sale into a V3 pool should revert with IIA and a note, got reverted=%v why=%q note=%q", out[1].Reverted, out[1].Why, out[1].Note)
		}
		if !out[2].OK {
			t.Errorf("a wallet-to-wallet transfer should work: %s %s", out[2].Why, out[2].Error)
		}
	})

	t.Run("a deep V3 pool beats a thin V2 pair", func(t *testing.T) {
		token, _ := forktest.LaunchV3(t, ctx, ws.Node(), c, "CleanToken", 9, 500)
		forktest.AddV2(t, ctx, ws.Node(), c, token, 1)
		opened(t, token, "PancakeSwap V3", "0.05%", "")
		if n := len(ws.Lab().Info.Pools); n != 2 {
			t.Errorf("the lab should list the V2 pair too, found %d pools", n)
		}
	})

	t.Run("a deep V2 pair beats a thin V3 pool, and the user can switch", func(t *testing.T) {
		token := forktest.Launch(t, ctx, ws.Node(), c, "CleanToken")
		v3 := forktest.AddV3(t, ctx, ws.Node(), c, token, 1, 2500)
		opened(t, token, "PancakeSwap V2", "", "")
		if out := run(t, ctx, ws, "buy 0.1, sell all"); !out[0].OK || !out[1].OK {
			t.Errorf("trading on V2: %+v", out)
		}
		s, err := ws.OpenToken(ctx, token, v3)
		if err != nil || s.Info.DEX != "PancakeSwap V3" {
			t.Fatalf("switching to the V3 pool: %v %s", err, s.Info.DEX)
		}
		if out := run(t, ctx, ws, "buy 0.1, sell all"); !out[0].OK || !out[1].OK {
			t.Errorf("trading on the thin V3 pool: %+v", out)
		}
	})

	t.Run("a taxed token paired with USDT", func(t *testing.T) {
		usdt := c.Stables[0]
		token := forktest.LaunchAgainst(t, ctx, ws.Node(), c, "TaxToken", usdt.Address, evm.Ether(5))
		opened(t, token, "PancakeSwap V2", "", "USDT")
		out := run(t, ctx, ws, "buy 0.1, sell 50%")
		near(t, out[0], 5)
		near(t, out[1], 10)
		if !out[1].OK {
			t.Errorf("selling back through USDT: %s %s", out[1].Why, out[1].Error)
		}
	})
}

func args(vals ...any) []json.RawMessage {
	out := make([]json.RawMessage, len(vals))
	for i, v := range vals {
		out[i], _ = json.Marshal(v)
	}
	return out
}

func fn(t *testing.T, info *contract.Info, name string) contract.Function {
	t.Helper()
	for _, f := range info.Functions {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("%s has no function %s", info.Address, name)
	return contract.Function{}
}

// The contract panel on the Vault fixture, loaded from its pasted ABI.
func TestContractPanel(t *testing.T) {
	ws, ctx := open(t)
	vaultABI, _ := forktest.Artifact(t, "Vault")
	vault := forktest.Deploy(t, ctx, ws.Node(), "Vault")
	owner := forktest.Deployer.Hex()
	stranger := "0x00000000000000000000000000000000000Be11a"

	info, err := ws.Load(ctx, vault, contract.LoadOptions{PastedABI: vaultABI})
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != "pasted ABI" || !strings.EqualFold(info.Owner, owner) || info.Proxy != nil {
		t.Fatalf("source %q owner %q proxy %v", info.Source, info.Owner, info.Proxy)
	}
	req := func(name, from string, a ...any) contract.Request {
		return contract.Request{Address: vault.Hex(), Selector: fn(t, info, name).Selector, Args: args(a...), From: from}
	}

	t.Run("read a tuple", func(t *testing.T) {
		r, err := ws.Read(ctx, req("getConfig", stranger))
		if err != nil || !r.OK || len(r.Outputs) != 1 {
			t.Fatalf("%+v %v", r, err)
		}
		parts := r.Outputs[0].Value.([]contract.Value)
		if parts[1].Name != "fee" || parts[1].Value != "30" || parts[2].Value != true {
			t.Errorf("getConfig = %+v", parts)
		}
	})

	t.Run("read that panics", func(t *testing.T) {
		r, _ := ws.Read(ctx, req("divide", stranger, "1", "0"))
		if r.OK || !strings.Contains(r.Reason, "division by zero") {
			t.Errorf("divide by zero: %+v", r)
		}
	})

	t.Run("write a tuple as the owner, then undo", func(t *testing.T) {
		keeper := "0x000000000000000000000000000000000000beef"
		r, err := ws.Send(ctx, req("configure", owner, map[string]any{"keeper": keeper, "fee": 500, "open": false}))
		if err != nil || !r.OK {
			t.Fatalf("configure: %+v %v", r, err)
		}
		if len(r.Events) != 1 || r.Events[0].Name != "Configured" || len(r.Storage) == 0 {
			t.Errorf("events %+v storage %+v", r.Events, r.Storage)
		}
		if r.Trace == nil || r.Trace.Function != "configure" {
			t.Errorf("trace %+v", r.Trace)
		}
		got, _ := ws.Read(ctx, req("getConfig", stranger))
		if got.Outputs[0].Value.([]contract.Value)[1].Value != "500" {
			t.Errorf("fee after configure: %+v", got.Outputs)
		}
		if _, err := ws.Undo(ctx); err != nil {
			t.Fatal(err)
		}
		got, _ = ws.Read(ctx, req("getConfig", stranger))
		if got.Outputs[0].Value.([]contract.Value)[1].Value != "30" {
			t.Errorf("fee after undo: %+v", got.Outputs)
		}
	})

	t.Run("custom errors", func(t *testing.T) {
		r, _ := ws.Send(ctx, req("configure", stranger, []any{stranger, 1, true}))
		if !r.Reverted || !strings.Contains(r.Reason, "NotOwner(") {
			t.Errorf("a stranger configuring: %+v", r.Reason)
		}
		r, _ = ws.Send(ctx, req("withdraw", stranger, "5"))
		if !r.Reverted || !strings.Contains(r.Reason, "TooMuch(5, 0)") {
			t.Errorf("withdrawing too much: %q", r.Reason)
		}
	})

	t.Run("payable with value and arrays", func(t *testing.T) {
		d := req("deposit", stranger)
		d.Value = "1.5"
		r, err := ws.Send(ctx, d)
		if err != nil || !r.OK {
			t.Fatalf("deposit: %+v %v", r, err)
		}
		gained := false
		for _, c := range r.Coins {
			gained = gained || (strings.EqualFold(c.Address, vault.Hex()) && c.Delta == "+1.5")
		}
		if !gained {
			t.Errorf("the vault should gain 1.5 BNB: %+v", r.Coins)
		}
		r, _ = ws.Send(ctx, req("setLimits", owner, []string{"1", "2", "3"}))
		if !r.OK {
			t.Fatalf("setLimits: %s", r.Reason)
		}
		n, _ := ws.Read(ctx, req("limitCount", stranger))
		if n.Outputs[0].Value != "3" {
			t.Errorf("limitCount = %v", n.Outputs)
		}
	})

	t.Run("one undo history across both panels", func(t *testing.T) {
		before := len(ws.History())
		run(t, ctx, ws, "wait 1h")
		ws.Send(ctx, req("deposit", stranger))
		out := run(t, ctx, ws, "undo")
		if !strings.Contains(out[0].Note, "deposit") || len(ws.History()) != before+1 {
			t.Errorf("the lab's undo should take back the contract call first: %q, %d entries", out[0].Note, len(ws.History()))
		}
	})
}

// A proxy is seen through, and a contract without an ABI is still usable.
func TestProxyAndUnverified(t *testing.T) {
	ws, ctx := open(t)
	impl := forktest.Deploy(t, ctx, ws.Node(), "Vault")
	init := append(common.FromHex(contract.Selector("initialize(address)")), common.LeftPadBytes(forktest.Deployer.Bytes(), 32)...)
	initArg := encodeBytes(init)
	proxy := forktest.Deploy(t, ctx, ws.Node(), "FixtureProxy", append(common.LeftPadBytes(impl.Bytes(), 32), initArg...))

	info, err := ws.Load(ctx, proxy, contract.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Proxy == nil || info.Proxy.Kind != "EIP-1967" || !strings.EqualFold(info.Proxy.Implementation, impl.Hex()) {
		t.Fatalf("proxy %+v", info.Proxy)
	}
	if info.Source != "bytecode" || info.Unnamed == 0 {
		t.Errorf("an unverified implementation should be guessed from bytecode, with some selectors unnamed: %s, %d", info.Source, info.Unnamed)
	}
	if !strings.EqualFold(info.Owner, forktest.Deployer.Hex()) {
		t.Errorf("owner() through the proxy = %q", info.Owner)
	}
	// limitCount() is not in the built-in table: name it by hand and call it through the proxy.
	sel := contract.Selector("limitCount()")
	found := false
	for _, f := range info.Functions {
		found = found || (f.Selector == sel && f.Name == "")
	}
	if !found {
		t.Fatalf("selector %s should be listed, unnamed", sel)
	}
	r, err := ws.Read(ctx, contract.Request{Address: proxy.Hex(), Selector: sel, Signature: "limitCount()", From: forktest.Deployer.Hex()})
	if err != nil || !r.OK || len(r.Outputs) != 1 {
		t.Errorf("limitCount through the proxy: %+v %v", r, err)
	}
	// A token found by bytecode: transfer is a built-in signature, and its token changes add up.
	tok := forktest.Launch(t, ctx, ws.Node(), ws.Fork.Chain, "CleanToken")
	if _, err := ws.Load(ctx, tok, contract.LoadOptions{}); err != nil {
		t.Fatal(err)
	}
	tx, _ := ws.Send(ctx, contract.Request{Address: tok.Hex(), Selector: contract.Selector("transfer(address,uint256)"), Args: args("0x000000000000000000000000000000000000beef", "1000000000000000000"), From: forktest.Deployer.Hex()})
	if !tx.OK || len(tx.Tokens) != 2 || tx.Tokens[1].Delta != "+1" || tx.Tokens[1].Symbol != "CLEAN" {
		t.Errorf("token changes: %+v", tx.Tokens)
	}
}

// encodeBytes ABI-encodes one dynamic bytes value as a constructor's second argument would be,
// after a static first argument: offset 0x40, length, data padded to 32.
func encodeBytes(b []byte) []byte {
	out := common.LeftPadBytes(big.NewInt(0x40).Bytes(), 32)
	out = append(out, common.LeftPadBytes(big.NewInt(int64(len(b))).Bytes(), 32)...)
	padded := make([]byte, (len(b)+31)/32*32)
	copy(padded, b)
	return append(out, padded...)
}

// chainState is what undo and reset must put back: the clock, the wallet's coin and tokens, and
// the pool's reserves.
type chainState struct {
	Block, Time        uint64
	Coin, Held         string
	Reserve0, Reserve1 string
}

func stateNow(t *testing.T, ctx context.Context, ws *workspace.Workspace) chainState {
	t.Helper()
	node, s := ws.Node(), ws.Lab()
	h, err := node.Client.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	coin, err := node.Client.BalanceAt(ctx, s.Wallet(), nil)
	if err != nil {
		t.Fatal(err)
	}
	held, err := evm.CallBig(ctx, node, common.HexToAddress(s.Info.Token), "balanceOf", s.Wallet())
	if err != nil {
		t.Fatal(err)
	}
	res, err := evm.Call(ctx, node, common.HexToAddress(s.Info.Pool), "getReserves")
	if err != nil || len(res) != 3 {
		t.Fatalf("getReserves: %v", err)
	}
	return chainState{h.Number.Uint64(), h.Time, coin.String(), held.String(), res[0].(*big.Int).String(), res[1].(*big.Int).String()}
}

// Undo and reset must leave the fork exactly as it was, not just the tokens the wallet holds.
func TestUndoAndReset(t *testing.T) {
	ws, ctx := open(t)
	start := ws.Fork.Block
	callerCoin, err := ws.Node().Client.BalanceAt(ctx, common.HexToAddress(ws.Fork.Caller), nil)
	if err != nil {
		t.Fatal(err)
	}

	addr := token(t, ctx, ws, "TaxToken")
	run(t, ctx, ws, "buy 0.1")
	before := stateNow(t, ctx, ws)
	out := run(t, ctx, ws, "buy 0.2, sell 40%, transfer 10%, wait 1d, as owner call transfer(address,uint256) me 1000")
	for _, r := range out {
		if !r.OK {
			t.Fatalf("%s did not go through: %s %s", r.Step, r.Why, r.Error)
		}
	}
	if stateNow(t, ctx, ws) == before {
		t.Fatal("the steps changed nothing, so undo proves nothing")
	}
	run(t, ctx, ws, "undo, undo, undo, undo, undo")
	if after := stateNow(t, ctx, ws); after != before {
		t.Errorf("five undos did not restore the fork:\n before %+v\n after  %+v", before, after)
	}
	if n := len(ws.History()); n != 1 {
		t.Errorf("history holds %d entries after the undos, want the first buy only", n)
	}

	run(t, ctx, ws, "sell all, wait 2d, reset")
	h, err := ws.Node().Client.HeaderByNumber(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if h.Number.Uint64() != start {
		t.Errorf("reset left the fork at block %d, want its first block %d", h.Number, start)
	}
	if code, _ := ws.Node().Client.CodeAt(ctx, addr, nil); len(code) != 0 {
		t.Error("the token deployed after the fork started is still there after reset")
	}
	if c, _ := ws.Node().Client.BalanceAt(ctx, common.HexToAddress(ws.Fork.Caller), nil); c.Cmp(callerCoin) != 0 {
		t.Errorf("the test wallet holds %s after reset, want %s", c, callerCoin)
	}
	if n := len(ws.History()); n != 0 {
		t.Errorf("history holds %d entries after reset, want none", n)
	}
}
