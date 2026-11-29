// Package dex finds where a token trades and trades it there: Uniswap V2-style pairs and V3-style
// pools, paired with the chain's wrapped coin or with a stablecoin that the wrapped coin trades
// against on the same exchange.
package dex

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// ErrNoPool means none of the chain's exchanges has a pool holding the token against the wrapped
// coin or a stablecoin.
var ErrNoPool = errors.New("no pool")

// Pool is one pool: the token's own, or a bridge between the wrapped coin and a stablecoin.
type Pool struct {
	DEX     chains.DEX
	Address common.Address
	Fee     uint32      // V3 fee tier in millionths; 0 for a V2 pair, whose fee the router applies
	Pair    chains.Coin // what the pool pairs the token with (for a bridge: the stablecoin)
}

// FeeText is a V3 pool's fee tier as a percentage, "0.25%"; "" for a V2 pair.
func (p Pool) FeeText() string {
	if p.Fee == 0 {
		return ""
	}
	return strconv.FormatFloat(float64(p.Fee)/10000, 'f', -1, 64) + "%"
}

// Market is one way to trade the token: the native coin goes in as the wrapped coin, through the
// bridge pool to a stablecoin when the token's pool pairs it with one, then through the token's
// pool. Selling runs the same route backwards.
type Market struct {
	Chain  chains.Chain
	Token  common.Address
	Pool   Pool
	Bridge *Pool    // the wrapped coin and Pool.Pair on the same exchange; nil when Pool.Pair is the wrapped coin
	Depth  *big.Int // what Pool holds of Pool.Pair, valued in wei of the native coin
}

// Router is the router every trade on this market goes through.
func (m Market) Router() common.Address { return m.Pool.DEX.Router }

// Via is the stablecoin a trade passes through, or "" when the token pairs with the wrapped coin.
func (m Market) Via() string {
	if m.Bridge == nil {
		return ""
	}
	return m.Bridge.Pair.Symbol
}

// Name labels the market's own addresses for people; "" for any other address.
func (m Market) Name(a common.Address) string {
	switch {
	case a == m.Pool.Address:
		return "the pool"
	case a == m.Pool.DEX.Router:
		return "the router"
	case m.Bridge != nil && a == m.Bridge.Address:
		return "the W" + m.Chain.Native + "/" + m.Bridge.Pair.Symbol + " pool"
	}
	if c, ok := m.Chain.Coin(a); ok {
		return c.Symbol
	}
	return ""
}

// route is the tokens a trade passes through, in order, and the V3 fee of each hop between two.
func (m Market) route(buy bool) ([]common.Address, []uint32) {
	tokens := []common.Address{m.Chain.Wrapped}
	var fees []uint32
	if m.Bridge != nil {
		tokens = append(tokens, m.Bridge.Pair.Address)
		fees = append(fees, m.Bridge.Fee)
	}
	tokens = append(tokens, m.Token)
	fees = append(fees, m.Pool.Fee)
	if !buy {
		slices.Reverse(tokens)
		slices.Reverse(fees)
	}
	return tokens, fees
}

// Path is a V3 swap path: each token's 20 bytes, with the 3-byte fee tier of the pool that leads
// to the next token between them.
func Path(tokens []common.Address, fees []uint32) []byte {
	out := append([]byte{}, tokens[0].Bytes()...)
	for i, f := range fees {
		out = append(out, byte(f>>16), byte(f>>8), byte(f))
		out = append(out, tokens[i+1].Bytes()...)
	}
	return out
}

// Quote is what the route pays out for amountIn by the pools' own maths, before any tax the token
// takes: the V2 router's getAmountsOut, or the V3 quoter. nil when it can't quote.
func (m Market) Quote(ctx context.Context, n *anvil.Node, amountIn *big.Int, buy bool) *big.Int {
	tokens, fees := m.route(buy)
	return quote(ctx, n, m.Pool.DEX, tokens, fees, amountIn)
}

func quote(ctx context.Context, n *anvil.Node, d chains.DEX, tokens []common.Address, fees []uint32, amountIn *big.Int) *big.Int {
	if amountIn == nil || amountIn.Sign() <= 0 {
		return nil
	}
	if d.Kind == chains.V3 {
		v, err := evm.Call(ctx, n, d.Quoter, "quoteExactInput", Path(tokens, fees), amountIn)
		if err != nil || len(v) != 4 {
			return nil
		}
		out, _ := v[0].(*big.Int)
		return out
	}
	v, err := evm.Call(ctx, n, d.Router, "getAmountsOut", amountIn, tokens)
	if err != nil || len(v) != 1 {
		return nil
	}
	amounts, ok := v[0].([]*big.Int)
	if !ok || len(amounts) != len(tokens) {
		return nil
	}
	return amounts[len(amounts)-1]
}

// Holdings is what the token's pool holds of the token and of the coin it is paired with: a V2
// pair's reserves, a V3 pool's balances.
func (m Market) Holdings(ctx context.Context, n *anvil.Node) (token, paired *big.Int, err error) {
	if m.Pool.DEX.Kind == chains.V3 {
		if token, err = evm.CallBig(ctx, n, m.Token, "balanceOf", m.Pool.Address); err != nil {
			return nil, nil, err
		}
		paired, err = evm.CallBig(ctx, n, m.Pool.Pair.Address, "balanceOf", m.Pool.Address)
		return token, paired, err
	}
	v, err := evm.Call(ctx, n, m.Pool.Address, "getReserves")
	if err != nil || len(v) != 3 {
		return nil, nil, errors.Join(err, errors.New("getReserves returned nothing"))
	}
	t0, err := evm.CallAddr(ctx, n, m.Pool.Address, "token0")
	if err != nil {
		return nil, nil, err
	}
	r0, r1 := v[0].(*big.Int), v[1].(*big.Int)
	if t0 == m.Token {
		return r0, r1, nil
	}
	return r1, r0, nil
}

// Tx is a transaction for the wallet to send.
type Tx struct {
	To    common.Address
	Value *big.Int
	Data  []byte
}

// exactInputParams is SwapRouter02's ExactInputParams, which the PancakeSwap Smart Router shares.
type exactInputParams struct {
	Path             []byte
	Recipient        common.Address
	AmountIn         *big.Int
	AmountOutMinimum *big.Int
}

func deadline() *big.Int { return big.NewInt(time.Now().Add(10 * 365 * 24 * time.Hour).Unix()) }

// BuyTx spends value of the native coin on the token for wallet, accepting any amount out. On V2
// the fee-on-transfer variant is used so a taxed buy goes through and the tax shows as a
// shortfall; on V3 the router wraps the coin sent with the call and the pool pays the wallet.
func (m Market) BuyTx(wallet common.Address, value *big.Int) (Tx, error) {
	tokens, fees := m.route(true)
	var data []byte
	var err error
	if m.Pool.DEX.Kind == chains.V3 {
		data, err = evm.ABI.Pack("exactInput", exactInputParams{Path(tokens, fees), wallet, value, new(big.Int)})
	} else {
		data, err = evm.ABI.Pack("swapExactETHForTokensSupportingFeeOnTransferTokens", new(big.Int), tokens, wallet, deadline())
	}
	return Tx{To: m.Router(), Value: value, Data: data}, err
}

// SellTx sells amount of the wallet's tokens for the native coin, accepting any amount out; the
// router must be approved first. On V3 the last pool pays the wrapped coin to the router, which
// unwraps it to the wallet in the same call.
func (m Market) SellTx(wallet common.Address, amount *big.Int) (Tx, error) {
	tokens, fees := m.route(false)
	if m.Pool.DEX.Kind != chains.V3 {
		data, err := evm.ABI.Pack("swapExactTokensForETHSupportingFeeOnTransferTokens", amount, new(big.Int), tokens, wallet, deadline())
		return Tx{To: m.Router(), Data: data}, err
	}
	swap, err := evm.ABI.Pack("exactInput", exactInputParams{Path(tokens, fees), m.Router(), amount, new(big.Int)})
	if err != nil {
		return Tx{}, err
	}
	unwrap, err := evm.ABI.Pack("unwrapWETH9", new(big.Int), wallet)
	if err != nil {
		return Tx{}, err
	}
	data, err := evm.ABI.Pack("multicall", [][]byte{swap, unwrap})
	return Tx{To: m.Router(), Data: data}, err
}

// ApproveTx lets the router move amount of the wallet's tokens.
func (m Market) ApproveTx(amount *big.Int) (Tx, error) {
	data, err := evm.ABI.Pack("approve", m.Router(), amount)
	return Tx{To: m.Token, Data: data}, err
}

func send(ctx context.Context, n *anvil.Node, wallet common.Address, tx Tx, err error) (*types.Receipt, error) {
	if err != nil {
		return nil, err
	}
	return n.Send(ctx, wallet, tx.To, tx.Value, tx.Data)
}

// Buy sends BuyTx from wallet on the fork.
func (m Market) Buy(ctx context.Context, n *anvil.Node, wallet common.Address, value *big.Int) (*types.Receipt, error) {
	tx, err := m.BuyTx(wallet, value)
	return send(ctx, n, wallet, tx, err)
}

// Approve sends ApproveTx from wallet on the fork.
func (m Market) Approve(ctx context.Context, n *anvil.Node, wallet common.Address, amount *big.Int) (*types.Receipt, error) {
	tx, err := m.ApproveTx(amount)
	return send(ctx, n, wallet, tx, err)
}

// Sell sends SellTx from wallet on the fork; Approve first.
func (m Market) Sell(ctx context.Context, n *anvil.Node, wallet common.Address, amount *big.Int) (*types.Receipt, error) {
	tx, err := m.SellTx(wallet, amount)
	return send(ctx, n, wallet, tx, err)
}

// Describe names the market for people: "PancakeSwap V3 0.25%, paired with USDT".
func (m Market) Describe() string {
	s := m.Pool.DEX.Name
	if f := m.Pool.FeeText(); f != "" {
		s += " " + f
	}
	return s + ", paired with " + m.Pool.Pair.Symbol
}

// noPool explains ErrNoPool with what was looked at.
func noPool(c chains.Chain, coins []chains.Coin) error {
	names := make([]string, len(c.DEXes))
	for i, d := range c.DEXes {
		names[i] = d.Name
	}
	symbols := make([]string, len(coins))
	for i, k := range coins {
		symbols[i] = k.Symbol
	}
	return fmt.Errorf("%w: the token has no pool with liquidity on %s against %s", ErrNoPool, or(names), or(symbols))
}

func or(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " or " + list[len(list)-1]
}
