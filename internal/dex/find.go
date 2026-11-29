package dex

import (
	"context"
	"fmt"
	"math/big"
	"slices"
	"sync"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Find lists the markets for token on all the chain's exchanges, deepest first. A pool's depth is
// what it holds of the coin it pairs the token with, valued in the native coin, so the first
// market is the one a trade moves least. Pools holding none of the token or none of the coin are
// left out, and so are pools paired with a stablecoin the wrapped coin has no pool with on the
// same exchange.
func Find(ctx context.Context, n *anvil.Node, c chains.Chain, token common.Address) ([]Market, error) {
	if token == c.Wrapped {
		return nil, fmt.Errorf("%w: this is W%s itself, which swaps 1:1 with %s", ErrNoPool, c.Native, c.Native)
	}
	coins := []chains.Coin{c.WrappedCoin()}
	for _, s := range c.Stables {
		if s.Address != token {
			coins = append(coins, s)
		}
	}
	var probes []Pool
	for _, d := range c.DEXes {
		for _, k := range coins {
			probes = append(probes, tiers(d, k)...)
		}
	}
	pools, err := lookup(ctx, n, token, probes)
	if len(pools) == 0 {
		if err != nil {
			return nil, fmt.Errorf("look up the token's pools: %w", err)
		}
		return nil, noPool(c, coins)
	}

	// One bridge per exchange and stablecoin that a pool pairs the token with.
	type want struct {
		dex  chains.DEX
		coin chains.Coin
	}
	var wants []want
	for _, p := range pools {
		w := want{p.DEX, p.Pair}
		if p.Pair.Address != c.Wrapped && !slices.ContainsFunc(wants, func(x want) bool { return x.dex.Name == w.dex.Name && x.coin == w.coin }) {
			wants = append(wants, w)
		}
	}
	bridges := make([]*bridge, len(wants))
	each(len(wants), func(i int) { bridges[i] = findBridge(ctx, n, c, wants[i].dex, wants[i].coin) })

	var out []Market
	for _, p := range pools {
		m := Market{Chain: c, Token: token, Pool: p.Pool, Depth: p.paired}
		if p.Pair.Address != c.Wrapped {
			i := slices.IndexFunc(wants, func(x want) bool { return x.dex.Name == p.DEX.Name && x.coin == p.Pair })
			b := bridges[i]
			if b == nil {
				continue // the stablecoin can't be reached from the native coin on this exchange
			}
			m.Bridge = &b.pool
			m.Depth = new(big.Int).Quo(new(big.Int).Mul(p.paired, b.out), b.in)
		}
		out = append(out, m)
	}
	if len(out) == 0 {
		return nil, noPool(c, coins)
	}
	slices.SortStableFunc(out, func(a, b Market) int { return b.Depth.Cmp(a.Depth) })
	return out, nil
}

// tiers is every pool an exchange can have for one pairing: a V2 pair, or a V3 pool per fee tier.
func tiers(d chains.DEX, pair chains.Coin) []Pool {
	if d.Kind != chains.V3 {
		return []Pool{{DEX: d, Pair: pair}}
	}
	out := make([]Pool, len(d.Fees))
	for i, f := range d.Fees {
		out[i] = Pool{DEX: d, Fee: f, Pair: pair}
	}
	return out
}

// found is a pool that exists, with what it holds of the coin it pairs the token with.
type found struct {
	Pool
	paired *big.Int
}

// lookup asks each probe's factory for its pool of token and keeps the pools that hold some of
// both sides. The error is the first lookup that failed, so a dead RPC isn't read as "no pool".
func lookup(ctx context.Context, n *anvil.Node, token common.Address, probes []Pool) ([]found, error) {
	results := make([]*found, len(probes))
	var mu sync.Mutex
	var first error
	each(len(probes), func(i int) {
		p := probes[i]
		addr, err := poolAddress(ctx, n, p.DEX, token, p.Pair.Address, p.Fee)
		if err == nil && addr != (common.Address{}) {
			var held, paired *big.Int
			if held, err = evm.CallBig(ctx, n, token, "balanceOf", addr); err == nil {
				paired, err = evm.CallBig(ctx, n, p.Pair.Address, "balanceOf", addr)
			}
			if err == nil && held.Sign() > 0 && paired.Sign() > 0 {
				p.Address = addr
				results[i] = &found{p, paired}
			}
		}
		if err != nil {
			mu.Lock()
			if first == nil {
				first = err
			}
			mu.Unlock()
		}
	})
	var out []found
	for _, r := range results {
		if r != nil {
			out = append(out, *r)
		}
	}
	return out, first
}

func poolAddress(ctx context.Context, n *anvil.Node, d chains.DEX, a, b common.Address, fee uint32) (common.Address, error) {
	if d.Kind == chains.V3 {
		return evm.CallAddr(ctx, n, d.Factory, "getPool", a, b, new(big.Int).SetUint64(uint64(fee)))
	}
	return evm.CallAddr(ctx, n, d.Factory, "getPair", a, b)
}

// bridge is the deepest pool between the wrapped coin and a stablecoin on one exchange, and the
// rate it gives: in of the stablecoin sells for out of the native coin.
type bridge struct {
	pool    Pool
	in, out *big.Int
}

func findBridge(ctx context.Context, n *anvil.Node, c chains.Chain, d chains.DEX, coin chains.Coin) *bridge {
	pools, _ := lookup(ctx, n, c.Wrapped, tiers(d, coin))
	if len(pools) == 0 {
		return nil
	}
	best := slices.MaxFunc(pools, func(a, b found) int { return a.paired.Cmp(b.paired) })
	// 1,000 of the stablecoin: big enough that rounding doesn't matter, small enough not to move a
	// bridge deep enough to route through.
	in := new(big.Int).Mul(big.NewInt(1000), evm.Pow10(coin.Decimals))
	out := quote(ctx, n, d, []common.Address{coin.Address, c.Wrapped}, []uint32{best.Fee}, in)
	if out == nil || out.Sign() == 0 {
		return nil
	}
	return &bridge{best.Pool, in, out}
}

// each runs fn(0) to fn(count-1) a few at a time. Anvil fetches what the fork lacks from the
// upstream RPC, so independent lookups finish sooner side by side than one after another.
func each(count int, fn func(i int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, 8)
	for i := range count {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			fn(i)
		}()
	}
	wg.Wait()
}
