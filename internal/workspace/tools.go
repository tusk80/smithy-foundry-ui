package workspace

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Change is what a fork tool did: a line for the history, and the details for the page.
type Change struct {
	Label string   `json:"label"`
	Lines []string `json:"lines,omitempty"`
}

// apply runs fn after a snapshot. When fn succeeds its change joins the undo history; when it
// fails the fork goes back to the snapshot, so a half-done change never stays.
func (w *Workspace) apply(ctx context.Context, fn func() (*Change, error)) (*Change, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	mark, err := w.node.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshot the fork: %w", err)
	}
	ch, err := fn()
	if err != nil {
		w.node.Revert(ctx, mark)
		return nil, err
	}
	w.entries = append(w.entries, Entry{Kind: "fork", Fork: ch, mark: mark})
	return ch, nil
}

// who names an address in a sentence: "your wallet (0x12ab…34cd)", or just the short address.
// Call with mu held.
func (w *Workspace) who(a common.Address) string {
	short := a.Hex()[:6] + "…" + a.Hex()[38:]
	name := w.name(a)
	if name == "" {
		name = w.Book.Name(a)
	}
	if name == "" {
		return short
	}
	return name + " (" + short + ")"
}

func clock(ctx context.Context, n *anvil.Node) (uint64, time.Time, error) {
	h, err := n.Client.HeaderByNumber(ctx, nil)
	if err != nil {
		return 0, time.Time{}, err
	}
	return h.Number.Uint64(), time.Unix(int64(h.Time), 0).UTC(), nil
}

func stamp(t time.Time) string { return t.Format("2006-01-02 15:04:05") + " UTC" }

// SetBalance gives holder exactly amount (in whole units) of the native coin, or of an ERC-20
// when token is not the zero address. A token balance is written straight into the token's
// storage, in the slot its balanceOf reads; the total supply is left as it is.
func (w *Workspace) SetBalance(ctx context.Context, holder, token common.Address, amount string) (*Change, error) {
	return w.apply(ctx, func() (*Change, error) {
		n := w.node
		if token == (common.Address{}) {
			wei, err := evm.ParseUnits(amount, 18)
			if err != nil {
				return nil, err
			}
			before, err := n.Client.BalanceAt(ctx, holder, nil)
			if err != nil {
				return nil, err
			}
			if err := n.SetBalance(ctx, holder, wei); err != nil {
				return nil, err
			}
			native := w.Fork.Chain.Native
			return &Change{
				Label: fmt.Sprintf("gave %s %s %s", w.who(holder), evm.Units(wei, 18), native),
				Lines: []string{fmt.Sprintf("it held %s %s", evm.Units(before, 18), native)},
			}, nil
		}
		decimals, symbol := 18, "tokens"
		if v, err := evm.Call(ctx, n, token, "decimals"); err == nil && len(v) == 1 {
			if d, ok := v[0].(uint8); ok && d <= 36 {
				decimals = int(d)
			}
		}
		if v, err := evm.Call(ctx, n, token, "symbol"); err == nil && len(v) == 1 {
			if s, ok := v[0].(string); ok && s != "" {
				symbol = s
			}
		}
		raw, err := evm.ParseUnits(amount, decimals)
		if err != nil {
			return nil, err
		}
		before, err := evm.CallBig(ctx, n, token, "balanceOf", holder)
		if err != nil {
			return nil, fmt.Errorf("%s has no balanceOf: is it an ERC-20?", token.Hex())
		}
		where, slot, err := setTokenBalance(ctx, n, token, holder, raw)
		if err != nil {
			return nil, err
		}
		place := "the token"
		if where != token {
			place = w.who(where)
		}
		return &Change{
			Label: fmt.Sprintf("gave %s %s %s", w.who(holder), evm.Units(raw, decimals), symbol),
			Lines: []string{
				fmt.Sprintf("it held %s %s", evm.Units(before, decimals), symbol),
				fmt.Sprintf("wrote storage slot %s of %s, the one balanceOf reads", slot.Hex(), place),
				"the token's total supply did not change",
			},
		}, nil
	})
}

// setTokenBalance finds the storage slot token.balanceOf(holder) reads and writes amount there.
// The candidates are the slots the call touches (eth_createAccessList), then Solidity's and
// Vyper's layouts of a balances mapping in the first slots. Each is tried by writing amount and
// reading balanceOf back; a wrong guess is put back at once.
func setTokenBalance(ctx context.Context, n *anvil.Node, token, holder common.Address, amount *big.Int) (common.Address, common.Hash, error) {
	type candidate struct {
		addr common.Address
		slot common.Hash
	}
	var cands []candidate
	data, err := evm.ABI.Pack("balanceOf", holder)
	if err != nil {
		return common.Address{}, common.Hash{}, err
	}
	var list struct {
		AccessList []struct {
			Address     common.Address `json:"address"`
			StorageKeys []common.Hash  `json:"storageKeys"`
		} `json:"accessList"`
	}
	if err := n.RPC.CallContext(ctx, &list, "eth_createAccessList", map[string]any{"to": token, "data": hexutil.Bytes(data)}, "latest"); err == nil {
		for _, a := range list.AccessList {
			for _, k := range a.StorageKeys {
				cands = append(cands, candidate{a.Address, k})
			}
		}
	}
	key := common.BytesToHash(holder.Bytes())
	for i := int64(0); i < 32; i++ {
		base := common.BigToHash(big.NewInt(i))
		cands = append(cands, candidate{token, evm.MappingSlot(key, base)}, candidate{token, evm.MappingSlot(base, key)})
	}
	want := common.BigToHash(amount)
	tried := map[candidate]bool{}
	for _, c := range cands {
		if tried[c] {
			continue
		}
		tried[c] = true
		var before common.Hash
		if err := n.RPC.CallContext(ctx, &before, "eth_getStorageAt", c.addr, c.slot, "latest"); err != nil {
			return common.Address{}, common.Hash{}, err
		}
		if err := n.SetStorage(ctx, c.addr, c.slot, want); err != nil {
			return common.Address{}, common.Hash{}, err
		}
		if got, err := evm.CallBig(ctx, n, token, "balanceOf", holder); err == nil && got.Cmp(amount) == 0 {
			return c.addr, c.slot, nil
		}
		if err := n.SetStorage(ctx, c.addr, c.slot, before); err != nil {
			return common.Address{}, common.Hash{}, err
		}
	}
	return common.Address{}, common.Hash{}, errors.New("no single storage slot holds this balance: the token works it out from other numbers (a reflection or rebasing token). Buy it in the trade lab instead")
}

// Word is one storage slot's value, read three ways.
type Word struct {
	Address string `json:"address"`
	Slot    string `json:"slot"`
	Value   string `json:"value"`                // 32 bytes of hex
	Number  string `json:"number"`               // as an unsigned whole number
	AsAddr  string `json:"as_address,omitempty"` // when the word looks like a padded address
}

func wordOf(addr common.Address, slot, v common.Hash) Word {
	out := Word{Address: addr.Hex(), Slot: slot.Hex(), Value: v.Hex(), Number: v.Big().String()}
	if v.Big().Sign() > 0 && v.Big().BitLen() <= 160 && v.Big().BitLen() > 128 {
		out.AsAddr = common.BytesToAddress(v.Bytes()).Hex()
	}
	return out
}

// ReadSlot reads one storage slot of addr.
func (w *Workspace) ReadSlot(ctx context.Context, addr common.Address, slot common.Hash) (Word, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var v common.Hash
	if err := w.node.RPC.CallContext(ctx, &v, "eth_getStorageAt", addr, slot, "latest"); err != nil {
		return Word{}, err
	}
	return wordOf(addr, slot, v), nil
}

// WriteSlot sets one storage slot of addr to value.
func (w *Workspace) WriteSlot(ctx context.Context, addr common.Address, slot, value common.Hash) (*Change, error) {
	return w.apply(ctx, func() (*Change, error) {
		var before common.Hash
		if err := w.node.RPC.CallContext(ctx, &before, "eth_getStorageAt", addr, slot, "latest"); err != nil {
			return nil, err
		}
		if err := w.node.SetStorage(ctx, addr, slot, value); err != nil {
			return nil, err
		}
		return &Change{
			Label: fmt.Sprintf("wrote slot %s of %s", shortHash(slot), w.who(addr)),
			Lines: []string{"slot " + slot.Hex(), "was " + before.Hex(), "now " + value.Hex()},
		}, nil
	})
}

func shortHash(h common.Hash) string {
	if h.Big().BitLen() <= 32 {
		return h.Big().String()
	}
	s := h.Hex()
	return s[:10] + "…" + s[60:]
}

// SetCode replaces the code at addr: with code, or with the code at from when from is not the
// zero address. Empty code leaves addr a plain account.
func (w *Workspace) SetCode(ctx context.Context, addr, from common.Address, code []byte) (*Change, error) {
	return w.apply(ctx, func() (*Change, error) {
		n := w.node
		before, err := n.Client.CodeAt(ctx, addr, nil)
		if err != nil {
			return nil, err
		}
		what := fmt.Sprintf("%d bytes of pasted code", len(code))
		if from != (common.Address{}) {
			if code, err = n.Client.CodeAt(ctx, from, nil); err != nil {
				return nil, err
			}
			if len(code) == 0 {
				return nil, fmt.Errorf("%s has no code to copy", from.Hex())
			}
			what = fmt.Sprintf("the code of %s (%d bytes)", w.who(from), len(code))
		}
		if err := n.RPC.CallContext(ctx, nil, "anvil_setCode", addr, hexutil.Bytes(code)); err != nil {
			return nil, err
		}
		label := fmt.Sprintf("gave %s %s", w.who(addr), what)
		if len(code) == 0 {
			label = fmt.Sprintf("removed the code of %s", w.who(addr))
		}
		return &Change{Label: label, Lines: []string{fmt.Sprintf("it had %d bytes of code; its storage and balance are unchanged", len(before))}}, nil
	})
}

// Mine mines blocks empty blocks, interval seconds apart.
func (w *Workspace) Mine(ctx context.Context, blocks, interval uint64) (*Change, error) {
	if blocks == 0 || blocks > 100_000 {
		return nil, errors.New("mine between 1 and 100,000 blocks")
	}
	if interval == 0 || interval > 365*24*3600 {
		return nil, errors.New("blocks must be between 1 second and a year apart")
	}
	return w.apply(ctx, func() (*Change, error) {
		b0, t0, err := clock(ctx, w.node)
		if err != nil {
			return nil, err
		}
		if err := w.node.RPC.CallContext(ctx, nil, "anvil_mine", hexutil.Uint64(blocks), hexutil.Uint64(interval)); err != nil {
			return nil, err
		}
		b1, t1, err := clock(ctx, w.node)
		if err != nil {
			return nil, err
		}
		return &Change{
			Label: fmt.Sprintf("mined %d blocks, %ds apart", blocks, interval),
			Lines: []string{fmt.Sprintf("block %d → %d", b0, b1), fmt.Sprintf("clock %s → %s", stamp(t0), stamp(t1))},
		}, nil
	})
}

// SetTime mines one block at time at, which must be later than the fork's clock.
func (w *Workspace) SetTime(ctx context.Context, at time.Time) (*Change, error) {
	return w.apply(ctx, func() (*Change, error) {
		_, now, err := clock(ctx, w.node)
		if err != nil {
			return nil, err
		}
		if !at.After(now) {
			return nil, fmt.Errorf("the fork's clock is at %s; it can only move forward", stamp(now))
		}
		if err := w.node.RPC.CallContext(ctx, nil, "evm_setNextBlockTimestamp", hexutil.Uint64(at.Unix())); err != nil {
			return nil, err
		}
		if err := w.node.RPC.CallContext(ctx, nil, "anvil_mine", hexutil.Uint64(1)); err != nil {
			return nil, err
		}
		return &Change{
			Label: "moved the clock to " + stamp(at.UTC()),
			Lines: []string{"it was " + stamp(now) + "; one block was mined at the new time"},
		}, nil
	})
}
