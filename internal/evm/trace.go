package evm

import (
	"context"
	"encoding/hex"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
)

// frame is one call in geth's callTracer output, which Anvil serves for its own transactions.
type frame struct {
	Type   string         `json:"type"`
	From   common.Address `json:"from"`
	To     common.Address `json:"to"`
	Error  string         `json:"error,omitempty"`
	Revert string         `json:"revertReason,omitempty"`
	Output hexutil.Bytes  `json:"output,omitempty"`
	Calls  []frame        `json:"calls,omitempty"`
}

// WhyReverted follows a reverted transaction's call tree down to the call that failed first and
// says which contract it was and what it said, e.g. `in the token: "Trading not enabled"`.
func WhyReverted(ctx context.Context, n *anvil.Node, r *types.Receipt, name func(common.Address) string, token common.Address) string {
	if r == nil || r.Status != types.ReceiptStatusFailed {
		return ""
	}
	var f frame
	if err := n.RPC.CallContext(ctx, &f, "debug_traceTransaction", r.TxHash, map[string]any{"tracer": "callTracer"}); err != nil {
		return ""
	}
	var path []frame
	for {
		path = append(path, f)
		next := -1
		for i, c := range f.Calls {
			if c.Error != "" {
				next = i // the last failed call: earlier ones may have been caught
			}
		}
		if next < 0 {
			break
		}
		f = f.Calls[next]
	}
	where := "in " + name(f.To)
	if f.To != token {
		for _, c := range path[:len(path)-1] {
			if c.To == token {
				where += ", which the token called"
				break
			}
		}
	}
	if reason := revertReason(f); reason != "" {
		return where + ": " + reason
	}
	return where
}

var (
	errorSel = crypto.Keccak256([]byte("Error(string)"))[:4]
	panicSel = crypto.Keccak256([]byte("Panic(uint256)"))[:4]
	strArgs  = abi.Arguments{{Type: mustType("string")}}
)

// revertReason is what a failed call said: a require message, a panic code, a custom error's
// selector, or the node's own error ("out of gas"). "" when it said nothing.
func revertReason(f frame) string {
	out := []byte(f.Output)
	switch {
	case f.Revert != "":
		return `"` + f.Revert + `"`
	case len(out) >= 4 && string(out[:4]) == string(errorSel):
		if v, err := strArgs.Unpack(out[4:]); err == nil && len(v) == 1 {
			return `"` + v[0].(string) + `"`
		}
	case len(out) >= 36 && string(out[:4]) == string(panicSel):
		return "panic 0x" + new(big.Int).SetBytes(out[4:36]).Text(16)
	case len(out) >= 4:
		return "custom error 0x" + hex.EncodeToString(out[:4])
	}
	if e := strings.TrimSpace(f.Error); e != "" && !strings.EqualFold(e, "execution reverted") {
		return e
	}
	return ""
}

func mustType(t string) abi.Type {
	typ, err := abi.NewType(t, "", nil)
	if err != nil {
		panic(err)
	}
	return typ
}

// Move is one Transfer of the token in a transaction: where every token went, a tax included.
type Move struct {
	From     string `json:"from"` // a name for people ("the pair", "your wallet") or the address
	To       string `json:"to"`
	FromAddr string `json:"from_addr"`
	ToAddr   string `json:"to_addr"`
	Amount   string `json:"amount"`
}

// Moves lists the token's Transfer events in r, with addresses named.
func Moves(r *types.Receipt, token common.Address, decimals int, name func(common.Address) string) []Move {
	if r == nil {
		return nil
	}
	var out []Move
	for _, l := range r.Logs {
		if l.Address != token || len(l.Topics) != 3 || l.Topics[0] != TransferTopic || len(l.Data) < 32 {
			continue
		}
		from := common.BytesToAddress(l.Topics[1].Bytes())
		to := common.BytesToAddress(l.Topics[2].Bytes())
		out = append(out, Move{From: name(from), To: name(to), FromAddr: from.Hex(), ToAddr: to.Hex(), Amount: Units(new(big.Int).SetBytes(l.Data[:32]), decimals)})
	}
	return out
}
