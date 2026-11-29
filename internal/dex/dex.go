// Package dex trades a token against the chain's wrapped coin through a Uniswap V2-style router.
package dex

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// ErrNoPair means the factory has no pair for the token against the wrapped coin.
var ErrNoPair = errors.New("no pair")

// Market trades one token against the wrapped coin through a V2 router.
type Market struct {
	Chain chains.Chain
	Token common.Address
	Pair  common.Address
}

// FindMarket looks up the token's pair against the wrapped coin.
func FindMarket(ctx context.Context, n *anvil.Node, c chains.Chain, token common.Address) (Market, error) {
	pair, err := evm.CallAddr(ctx, n, c.Factory, "getPair", token, c.Wrapped)
	if err != nil {
		return Market{}, fmt.Errorf("ask %s's factory for the pair: %w", c.DEX, err)
	}
	if pair == (common.Address{}) {
		return Market{}, fmt.Errorf("%w: the token has no %s pair against W%s; release 1 of Smithy trades V2-style pairs against the wrapped coin", ErrNoPair, c.DEX, c.Native)
	}
	return Market{Chain: c, Token: token, Pair: pair}, nil
}

func (m Market) path(buy bool) []common.Address {
	if buy {
		return []common.Address{m.Chain.Wrapped, m.Token}
	}
	return []common.Address{m.Token, m.Chain.Wrapped}
}

// Quote is the router's getAmountsOut: what the pool pays for amountIn with the pool's own fee,
// before any tax the token takes. nil when the router can't quote.
func (m Market) Quote(ctx context.Context, n *anvil.Node, amountIn *big.Int, buy bool) *big.Int {
	v, err := evm.Call(ctx, n, m.Chain.Router, "getAmountsOut", amountIn, m.path(buy))
	if err != nil || len(v) != 1 {
		return nil
	}
	amounts, ok := v[0].([]*big.Int)
	if !ok || len(amounts) != 2 {
		return nil
	}
	return amounts[1]
}

// Reserves is what the pair holds of the token and of the wrapped coin.
func (m Market) Reserves(ctx context.Context, n *anvil.Node) (token, wrapped *big.Int, err error) {
	v, err := evm.Call(ctx, n, m.Pair, "getReserves")
	if err != nil || len(v) != 3 {
		return nil, nil, errors.Join(err, errors.New("getReserves returned nothing"))
	}
	t0, err := evm.CallAddr(ctx, n, m.Pair, "token0")
	if err != nil {
		return nil, nil, err
	}
	r0, r1 := v[0].(*big.Int), v[1].(*big.Int)
	if t0 == m.Token {
		return r0, r1, nil
	}
	return r1, r0, nil
}

func deadline() *big.Int { return big.NewInt(time.Now().Add(10 * 365 * 24 * time.Hour).Unix()) }

// Buy spends value of the native coin on the token from wallet. The fee-on-transfer variant is
// used so a taxed token's buy goes through and the tax shows up as a shortfall.
func (m Market) Buy(ctx context.Context, n *anvil.Node, wallet common.Address, value *big.Int) (*types.Receipt, error) {
	data, err := evm.ABI.Pack("swapExactETHForTokensSupportingFeeOnTransferTokens", new(big.Int), m.path(true), wallet, deadline())
	if err != nil {
		return nil, err
	}
	return n.Send(ctx, wallet, m.Chain.Router, value, data)
}

// Approve lets the router move amount of the wallet's tokens.
func (m Market) Approve(ctx context.Context, n *anvil.Node, wallet common.Address, amount *big.Int) (*types.Receipt, error) {
	data, err := evm.ABI.Pack("approve", m.Chain.Router, amount)
	if err != nil {
		return nil, err
	}
	return n.Send(ctx, wallet, m.Token, nil, data)
}

// Sell sells amount of the token for the native coin; Approve it first.
func (m Market) Sell(ctx context.Context, n *anvil.Node, wallet common.Address, amount *big.Int) (*types.Receipt, error) {
	data, err := evm.ABI.Pack("swapExactTokensForETHSupportingFeeOnTransferTokens", amount, new(big.Int), m.path(false), wallet, deadline())
	if err != nil {
		return nil, err
	}
	return n.Send(ctx, wallet, m.Chain.Router, nil, data)
}
