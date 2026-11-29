// Package evm has the small pieces every part of Smithy shares: ABI calls, calldata from a
// typed signature, revert reasons, token moves and amount formatting.
package evm

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
)

const abiJSON = `[
 {"name":"getAmountsOut","type":"function","stateMutability":"view","inputs":[{"type":"uint256"},{"type":"address[]"}],"outputs":[{"type":"uint256[]"}]},
 {"name":"swapExactETHForTokensSupportingFeeOnTransferTokens","type":"function","stateMutability":"payable","inputs":[{"type":"uint256"},{"type":"address[]"},{"type":"address"},{"type":"uint256"}],"outputs":[]},
 {"name":"swapExactTokensForETHSupportingFeeOnTransferTokens","type":"function","stateMutability":"nonpayable","inputs":[{"type":"uint256"},{"type":"uint256"},{"type":"address[]"},{"type":"address"},{"type":"uint256"}],"outputs":[]},
 {"name":"getPair","type":"function","stateMutability":"view","inputs":[{"type":"address"},{"type":"address"}],"outputs":[{"type":"address"}]},
 {"name":"getReserves","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"uint112"},{"type":"uint112"},{"type":"uint32"}]},
 {"name":"getPool","type":"function","stateMutability":"view","inputs":[{"type":"address"},{"type":"address"},{"type":"uint24"}],"outputs":[{"type":"address"}]},
 {"name":"quoteExactInput","type":"function","stateMutability":"nonpayable","inputs":[{"type":"bytes"},{"type":"uint256"}],"outputs":[{"type":"uint256"},{"type":"uint160[]"},{"type":"uint32[]"},{"type":"uint256"}]},
 {"name":"exactInput","type":"function","stateMutability":"payable","inputs":[{"type":"tuple","components":[{"name":"path","type":"bytes"},{"name":"recipient","type":"address"},{"name":"amountIn","type":"uint256"},{"name":"amountOutMinimum","type":"uint256"}]}],"outputs":[{"type":"uint256"}]},
 {"name":"unwrapWETH9","type":"function","stateMutability":"payable","inputs":[{"type":"uint256"},{"type":"address"}],"outputs":[]},
 {"name":"multicall","type":"function","stateMutability":"payable","inputs":[{"type":"bytes[]"}],"outputs":[{"type":"bytes[]"}]},
 {"name":"token0","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]},
 {"name":"transfer","type":"function","stateMutability":"nonpayable","inputs":[{"type":"address"},{"type":"uint256"}],"outputs":[{"type":"bool"}]},
 {"name":"approve","type":"function","stateMutability":"nonpayable","inputs":[{"type":"address"},{"type":"uint256"}],"outputs":[{"type":"bool"}]},
 {"name":"balanceOf","type":"function","stateMutability":"view","inputs":[{"type":"address"}],"outputs":[{"type":"uint256"}]},
 {"name":"totalSupply","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"uint256"}]},
 {"name":"name","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"string"}]},
 {"name":"symbol","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"string"}]},
 {"name":"decimals","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"uint8"}]},
 {"name":"owner","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]},
 {"name":"getOwner","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]}]`

// ABI holds the few functions Smithy calls on tokens, V2 pairs and routers, and V3 factories,
// quoters and routers.
var ABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(abiJSON))
	if err != nil {
		panic(err)
	}
	return a
}()

// TransferTopic is ERC-20 Transfer(address,address,uint256).
var TransferTopic = common.HexToHash("0xddf252ad1be2c89b69c2b068fc378daa952ba7f163c4a11628f55a4df523b3ef")

// Call reads one view function and returns its outputs.
func Call(ctx context.Context, n *anvil.Node, to common.Address, method string, args ...any) ([]any, error) {
	data, err := ABI.Pack(method, args...)
	if err != nil {
		return nil, err
	}
	out, err := n.Client.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
	if err != nil {
		return nil, err
	}
	return ABI.Unpack(method, out)
}

// CallBig reads one view function that returns a number.
func CallBig(ctx context.Context, n *anvil.Node, to common.Address, method string, args ...any) (*big.Int, error) {
	v, err := Call(ctx, n, to, method, args...)
	if err != nil {
		return nil, err
	}
	if len(v) != 1 {
		return nil, fmt.Errorf("%s: unexpected output", method)
	}
	b, ok := v[0].(*big.Int)
	if !ok {
		return nil, fmt.Errorf("%s: unexpected output", method)
	}
	return b, nil
}

// CallAddr reads one view function that returns an address.
func CallAddr(ctx context.Context, n *anvil.Node, to common.Address, method string, args ...any) (common.Address, error) {
	v, err := Call(ctx, n, to, method, args...)
	if err != nil || len(v) != 1 {
		return common.Address{}, errors.Join(err, errors.New(method+" returned nothing"))
	}
	a, _ := v[0].(common.Address)
	return a, nil
}

// GasCost is what a transaction paid for gas, in wei.
func GasCost(r *types.Receipt) *big.Int {
	price := r.EffectiveGasPrice
	if price == nil {
		price = new(big.Int)
	}
	return new(big.Int).Mul(new(big.Int).SetUint64(r.GasUsed), price)
}

// Ether is n whole coins in wei.
func Ether(n int64) *big.Int { return new(big.Int).Mul(big.NewInt(n), big.NewInt(1e18)) }

// Pow10 is 10^n.
func Pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// Units prints v at decimals with at most 6 places, trailing zeros cut.
func Units(v *big.Int, decimals int) string {
	if v == nil {
		return "0"
	}
	s := new(big.Rat).SetFrac(v, Pow10(decimals)).FloatString(6)
	s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
	if s == "0" && v.Sign() > 0 {
		return "<0.000001"
	}
	return s
}

// TaxPct is the share of expected that did not arrive, in percent with two places; nil without
// a baseline. More than expected (rounding, a reflection) is 0.
func TaxPct(expected, got *big.Int) *float64 {
	if expected == nil || expected.Sign() <= 0 || got == nil {
		return nil
	}
	short := new(big.Int).Sub(expected, got)
	if short.Sign() < 0 {
		short.SetInt64(0)
	}
	pct := float64(new(big.Int).Quo(new(big.Int).Mul(short, big.NewInt(10000)), expected).Int64()) / 100
	return &pct
}

// ParseUnits reads a decimal amount of whole units ("1000", "0.25", "1,000.5") into the
// smallest unit at decimals. It refuses negative amounts and more decimal places than decimals.
func ParseUnits(s string, decimals int) (*big.Int, error) {
	clean := strings.NewReplacer(",", "", "_", "", " ", "").Replace(strings.TrimSpace(s))
	r, ok := new(big.Rat).SetString(clean)
	if !ok || clean == "" || strings.ContainsAny(clean, "eE/") {
		return nil, fmt.Errorf("%q is not an amount", s)
	}
	if r.Sign() < 0 {
		return nil, fmt.Errorf("%q is negative", s)
	}
	r.Mul(r, new(big.Rat).SetInt(Pow10(decimals)))
	if !r.IsInt() {
		return nil, fmt.Errorf("%q has more than %d decimal places", s, decimals)
	}
	if r.Num().BitLen() > 256 {
		return nil, fmt.Errorf("%q is too large", s)
	}
	return new(big.Int).Set(r.Num()), nil
}

// ParseWord reads a 32-byte storage word or slot: a whole number ("5"), or hex of at most 32
// bytes ("0x5", an address), padded on the left.
func ParseWord(s string) (common.Hash, error) {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "0x") || strings.HasPrefix(s, "0X") {
		digits := s[2:]
		if len(digits)%2 == 1 {
			digits = "0" + digits
		}
		b, err := hex.DecodeString(digits)
		if err != nil || len(b) > 32 {
			return common.Hash{}, fmt.Errorf("%q is not hex of at most 32 bytes", s)
		}
		return common.BytesToHash(b), nil
	}
	n, ok := new(big.Int).SetString(s, 10)
	if !ok || n.Sign() < 0 || n.BitLen() > 256 {
		return common.Hash{}, fmt.Errorf("%q is not a whole number or 0x hex", s)
	}
	return common.BigToHash(n), nil
}

// MappingSlot is where a Solidity mapping at slot base keeps the value for key:
// keccak256(key . base), both as 32-byte words.
func MappingSlot(key, base common.Hash) common.Hash {
	return crypto.Keccak256Hash(key.Bytes(), base.Bytes())
}
