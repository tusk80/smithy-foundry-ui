// Package lab runs a token session on a fork: steps in order, what each one did, and undo.
package lab

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/dex"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
	"github.com/tusk80/smithy-foundry-ui/internal/steps"
)

// Info describes the session's token, market and fork.
type Info struct {
	ChainID     int64      `json:"chain_id"`
	ChainKey    string     `json:"chain_key"`
	Explorer    string     `json:"explorer"`
	Chain       string     `json:"chain"`
	Native      string     `json:"native"`
	Token       string     `json:"token"`
	Name        string     `json:"name,omitempty"`
	Symbol      string     `json:"symbol,omitempty"`
	Decimals    int        `json:"decimals"`
	TotalSupply string     `json:"total_supply,omitempty"`
	Owner       string     `json:"owner,omitempty"` // "" when the token has no owner() or getOwner()
	DEX         string     `json:"dex"`             // the exchange of the pool the lab trades in
	Pool        string     `json:"pool"`
	Fee         string     `json:"fee,omitempty"`         // a V3 pool's fee tier, "0.25%"
	Paired      string     `json:"paired"`                // what the pool pairs the token with: WBNB, USDT
	Via         string     `json:"via,omitempty"`         // the stablecoin trades pass through, when it is not the wrapped coin
	PoolToken   string     `json:"pool_token,omitempty"`  // what the pool holds of the token
	PoolPaired  string     `json:"pool_paired,omitempty"` // and of the coin it pairs it with
	Pools       []PoolInfo `json:"pools"`                 // every pool found for the token, deepest first
	Block       uint64     `json:"block"`
	Wallet      string     `json:"wallet"` // the throwaway wallet that trades
}

// PoolInfo is one pool the token trades in, for choosing another.
type PoolInfo struct {
	Address string `json:"address"`
	DEX     string `json:"dex"`
	Fee     string `json:"fee,omitempty"`
	Paired  string `json:"paired"`
	Depth   string `json:"depth"` // what the pool holds of Paired, valued in the native coin
}

// Result is what one step did. Amounts are decimal strings in whole units.
type Result struct {
	Step     string     `json:"step"`
	Symbol   string     `json:"symbol,omitempty"` // the token the step traded, as the lab's token can change
	Kind     string     `json:"kind"`
	OK       bool       `json:"ok"`                 // the step went through (a trade: and something arrived)
	Reverted bool       `json:"reverted,omitempty"` // the transaction reverted
	Error    string     `json:"error,omitempty"`    // why the step could not run
	Why      string     `json:"why,omitempty"`      // where a reverted transaction failed, and its reason
	Paid     string     `json:"paid,omitempty"`     // what went in: native for a buy, tokens for a sell or transfer
	Got      string     `json:"got,omitempty"`      // what arrived
	Expected string     `json:"expected,omitempty"` // the pool's quote before the trade (the amount sent, for a transfer)
	TaxPct   *float64   `json:"tax_pct,omitempty"`  // the share of Expected that did not arrive
	Gas      uint64     `json:"gas,omitempty"`
	TxHash   string     `json:"tx,omitempty"`    // the step's main transaction on the fork
	Moves    []evm.Move `json:"moves,omitempty"` // every Transfer of the token in the transaction
	Held     string     `json:"held"`            // tokens the wallet holds after the step
	Worth    string     `json:"worth,omitempty"` // the pool's quote for selling all of them now
	Clock    string     `json:"clock"`           // the fork's time after the step
	Note     string     `json:"note,omitempty"`
}

// ParseError is a line of steps that does not read; nothing in it ran.
type ParseError struct{ Err error }

func (e *ParseError) Error() string { return e.Err.Error() }
func (e *ParseError) Unwrap() error { return e.Err }

// NotTradableError means the token cannot be traded on this chain, whichever RPC is used.
type NotTradableError struct{ Reason string }

func (e *NotTradableError) Error() string { return e.Reason }

// Session is one token on one fork. It runs steps but does not snapshot them: the workspace
// that owns the fork keeps one undo history for everything done on it.
type Session struct {
	Info Info

	node    *anvil.Node
	market  dex.Market
	markets []dex.Market // every market found, deepest first
	wallet  common.Address
	owner   common.Address
}

// Open readies a session for token on node: it finds the token's pools, trades in the given one
// (the deepest when pool is the zero address), and funds a fresh wallet.
func Open(ctx context.Context, node *anvil.Node, c chains.Chain, token, pool common.Address) (*Session, error) {
	code, err := node.Client.CodeAt(ctx, token, nil)
	if err != nil {
		return nil, err
	}
	if len(code) == 0 {
		return nil, &NotTradableError{Reason: fmt.Sprintf("no contract at %s on %s", token.Hex(), c.Name)}
	}
	if len(c.DEXes) == 0 {
		return nil, &NotTradableError{Reason: fmt.Sprintf("Smithy knows no exchanges on %s, so the trade lab can't trade there; the contract panel and the fork tools work on any chain", c.Name)}
	}
	markets, err := dex.Find(ctx, node, c, token)
	if errors.Is(err, dex.ErrNoPool) {
		return nil, &NotTradableError{Reason: err.Error()}
	}
	if err != nil {
		return nil, err
	}
	m := markets[0]
	if pool != (common.Address{}) {
		i := slices.IndexFunc(markets, func(m dex.Market) bool { return m.Pool.Address == pool })
		if i < 0 {
			return nil, &NotTradableError{Reason: fmt.Sprintf("%s is not one of the token's pools with liquidity", pool.Hex())}
		}
		m = markets[i]
	}
	key, err := crypto.GenerateKey()
	if err != nil {
		return nil, err
	}
	p := &Session{node: node, market: m, markets: markets, wallet: crypto.PubkeyToAddress(key.PublicKey)}
	if err := node.SetBalance(ctx, p.wallet, evm.Ether(100)); err != nil {
		return nil, fmt.Errorf("fund the wallet: %w", err)
	}
	p.Info = Info{
		ChainID: c.ID, ChainKey: c.Key, Chain: c.Name, Explorer: c.Explorer, Native: c.Native, Token: token.Hex(), Decimals: 18,
		DEX: m.Pool.DEX.Name, Pool: m.Pool.Address.Hex(), Fee: m.Pool.FeeText(), Paired: m.Pool.Pair.Symbol, Via: m.Via(),
		Wallet: p.wallet.Hex(),
	}
	for _, o := range markets {
		p.Info.Pools = append(p.Info.Pools, PoolInfo{Address: o.Pool.Address.Hex(), DEX: o.Pool.DEX.Name, Fee: o.Pool.FeeText(), Paired: o.Pool.Pair.Symbol, Depth: evm.Units(o.Depth, 18)})
	}
	p.readToken(ctx)
	if t, paired, err := m.Holdings(ctx, node); err == nil {
		p.Info.PoolToken, p.Info.PoolPaired = p.tokens(t), evm.Units(paired, m.Pool.Pair.Decimals)
	}
	if b, err := node.Client.BlockNumber(ctx); err == nil {
		p.Info.Block = b
	}
	return p, nil
}

func (p *Session) readToken(ctx context.Context) {
	token := p.market.Token
	if v, err := evm.Call(ctx, p.node, token, "name"); err == nil && len(v) == 1 {
		p.Info.Name, _ = v[0].(string)
	}
	if v, err := evm.Call(ctx, p.node, token, "symbol"); err == nil && len(v) == 1 {
		p.Info.Symbol, _ = v[0].(string)
	}
	if v, err := evm.Call(ctx, p.node, token, "decimals"); err == nil && len(v) == 1 {
		if d, ok := v[0].(uint8); ok && d <= 36 {
			p.Info.Decimals = int(d)
		}
	}
	if s, err := evm.CallBig(ctx, p.node, token, "totalSupply"); err == nil {
		p.Info.TotalSupply = p.tokens(s)
	}
	for _, m := range []string{"owner", "getOwner"} {
		if a, err := evm.CallAddr(ctx, p.node, token, m); err == nil {
			p.owner, p.Info.Owner = a, a.Hex()
			break
		}
	}
}

// Wallet is the throwaway address the session trades from.
func (p *Session) Wallet() common.Address { return p.wallet }

// Owner is the token's owner() or getOwner(); the zero address when it has neither.
func (p *Session) Owner() common.Address { return p.owner }

// Run runs one trade, transfer, wait, owner call or status step. Undo and reset belong to the
// workspace and are refused here.
func (p *Session) Run(ctx context.Context, st steps.Step) Result {
	r := Result{Step: st.Text, Kind: st.Kind}
	switch st.Kind {
	case steps.KindBuy:
		p.buy(ctx, st, &r)
	case steps.KindSell:
		p.sell(ctx, st, &r)
	case steps.KindTransfer:
		p.transfer(ctx, st, &r)
	case steps.KindWait:
		if err := p.node.Warp(ctx, st.Seconds); err != nil {
			r.Error = "could not move the clock: " + err.Error()
		} else {
			r.OK = true
		}
	case steps.KindCall:
		p.call(ctx, st, &r)
	case steps.KindStatus:
		r.OK = true
	default:
		r.Error = st.Kind + " is not a trade step"
	}
	p.Finish(ctx, &r)
	return r
}

func (p *Session) buy(ctx context.Context, st steps.Step, r *Result) {
	r.Paid = evm.Units(st.Native, 18)
	if bal, err := p.node.Client.BalanceAt(ctx, p.wallet, nil); err == nil && bal.Cmp(new(big.Int).Add(st.Native, evm.Ether(1))) < 0 {
		p.node.SetBalance(ctx, p.wallet, new(big.Int).Add(st.Native, evm.Ether(10))) // a bigger buy is topped up, not refused
	}
	quote := p.market.Quote(ctx, p.node, st.Native, true)
	if quote != nil {
		r.Expected = p.tokens(quote)
	}
	before, err := p.held(ctx)
	if err != nil {
		r.Error = "could not read the wallet's balance"
		return
	}
	receipt, err := p.market.Buy(ctx, p.node, p.wallet, st.Native)
	if !p.sent(ctx, r, receipt, err) {
		return
	}
	after, err := p.held(ctx)
	if err != nil {
		r.Error = "could not read the wallet's balance"
		return
	}
	got := new(big.Int).Sub(after, before)
	r.Got, r.OK, r.TaxPct = p.tokens(got), got.Sign() > 0, evm.TaxPct(quote, got)
	if !r.OK {
		r.Note = "the buy went through but no tokens arrived"
	}
}

func (p *Session) sell(ctx context.Context, st steps.Step, r *Result) {
	amount, ok := p.amount(ctx, st, r)
	if !ok {
		return
	}
	quote := p.market.Quote(ctx, p.node, amount, false)
	if quote != nil {
		r.Expected = evm.Units(quote, 18)
	}
	if receipt, err := p.market.Approve(ctx, p.node, p.wallet, amount); !p.sent(ctx, r, receipt, err) {
		if r.Reverted {
			r.Note = "the token refused the approval, so the sale was never sent"
		}
		return
	}
	before, err := p.node.Client.BalanceAt(ctx, p.wallet, nil)
	if err != nil {
		r.Error = "could not read the wallet's balance"
		return
	}
	receipt, err := p.market.Sell(ctx, p.node, p.wallet, amount)
	if !p.sent(ctx, r, receipt, err) {
		r.Note = p.sellNote(r.Why)
		return
	}
	after, err := p.node.Client.BalanceAt(ctx, p.wallet, nil)
	if err != nil {
		r.Error = "could not read the wallet's balance"
		return
	}
	// The coin that arrived is the balance change plus the gas the sale burned.
	got := new(big.Int).Sub(after, before)
	got.Add(got, evm.GasCost(receipt))
	if got.Sign() < 0 {
		got.SetInt64(0)
	}
	r.Got, r.OK, r.TaxPct = evm.Units(got, 18), got.Sign() > 0, evm.TaxPct(quote, got)
	if !r.OK {
		r.Note = "the sale went through but paid nothing"
	}
}

// sellNote explains the reverts a trap token causes in the exchange rather than in itself.
func (p *Session) sellNote(why string) string {
	switch {
	case strings.Contains(why, "INSUFFICIENT_INPUT_AMOUNT"):
		// The V2 router measures what the pair received; nothing arrived, though the wallet sent it.
		return "the pool received none of the tokens sold: the token kept or redirected them (a 100% sell tax or a blocked transfer)"
	case strings.Contains(why, `"IIA"`):
		// A V3 pool checks that its balance grew by the full amount it was promised.
		note := "the pool received fewer tokens than were sold and refused the swap: the token takes a cut of transfers into the pool, which V3 pools never accept"
		for _, m := range p.markets {
			if m.Pool.DEX.Kind == chains.V2 {
				return note + ". It also has a " + m.Pool.DEX.Name + " pool, which takes taxed sales: pick it to measure the tax"
			}
		}
		return note
	}
	return ""
}

// transfer sends tokens to a fresh wallet and measures what arrived: a wallet-to-wallet tax.
func (p *Session) transfer(ctx context.Context, st steps.Step, r *Result) {
	amount, ok := p.amount(ctx, st, r)
	if !ok {
		return
	}
	key, _ := crypto.GenerateKey()
	to := crypto.PubkeyToAddress(key.PublicKey)
	data, err := evm.ABI.Pack("transfer", to, amount)
	if err != nil {
		r.Error = err.Error()
		return
	}
	r.Expected = r.Paid
	receipt, err := p.node.Send(ctx, p.wallet, p.market.Token, nil, data)
	if !p.sent(ctx, r, receipt, err) {
		return
	}
	got, err := evm.CallBig(ctx, p.node, p.market.Token, "balanceOf", to)
	if err != nil {
		r.Error = "could not read what arrived"
		return
	}
	r.Got, r.OK, r.TaxPct = p.tokens(got), got.Sign() > 0, evm.TaxPct(amount, got)
	r.Note = "sent to a fresh wallet " + to.Hex()
}

// call sends a function call to the token as its owner (or any address).
func (p *Session) call(ctx context.Context, st steps.Step, r *Result) {
	from := p.owner
	if st.As != "owner" {
		from = common.HexToAddress(st.As)
	} else if p.Info.Owner == "" {
		r.Error = "the token has no owner() or getOwner(): say who calls, e.g. \"as 0x… call pause()\""
		return
	}
	data, err := evm.PackCall(st.Sig, st.Args, p.wallet)
	if err != nil {
		r.Error = err.Error()
		return
	}
	if err := p.node.SetBalance(ctx, from, evm.Ether(10)); err != nil {
		r.Error = "could not fund the caller: " + err.Error()
		return
	}
	receipt, err := p.node.Send(ctx, from, p.market.Token, nil, data)
	if p.sent(ctx, r, receipt, err) {
		r.OK = true
		r.Note = "called by " + p.Name(from)
	}
}

// amount is a sell's or transfer's amount in the token's smallest unit, checked against what
// the wallet holds.
func (p *Session) amount(ctx context.Context, st steps.Step, r *Result) (*big.Int, bool) {
	held, err := p.held(ctx)
	if err != nil {
		r.Error = "could not read the wallet's balance"
		return nil, false
	}
	var amount *big.Int
	switch {
	case st.Tokens != nil:
		scaled := new(big.Rat).Mul(st.Tokens, new(big.Rat).SetInt(evm.Pow10(p.Info.Decimals)))
		amount = new(big.Int).Quo(scaled.Num(), scaled.Denom())
	case st.Percent.Cmp(big.NewRat(100, 1)) == 0:
		amount = new(big.Int).Set(held)
	default:
		share := new(big.Rat).Mul(new(big.Rat).SetInt(held), st.Percent)
		share.Quo(share, big.NewRat(100, 1))
		amount = new(big.Int).Quo(share.Num(), share.Denom())
	}
	r.Paid = p.tokens(amount)
	switch {
	case held.Sign() == 0:
		r.Error = "nothing to " + st.Kind + ": the wallet holds none of the token"
		return nil, false
	case amount.Sign() == 0:
		r.Error = "that is less than the token's smallest unit"
		return nil, false
	case amount.Cmp(held) > 0:
		r.Error = "the wallet holds only " + p.tokens(held)
		return nil, false
	}
	return amount, true
}

// sent records a transaction's gas, revert and token moves; false when there is nothing more to read.
func (p *Session) sent(ctx context.Context, r *Result, receipt *types.Receipt, err error) bool {
	if receipt != nil {
		r.Gas, r.TxHash = receipt.GasUsed, receipt.TxHash.Hex()
		r.Moves = evm.Moves(receipt, p.market.Token, p.Info.Decimals, p.Name)
		if receipt.Status == types.ReceiptStatusFailed {
			r.Reverted = true
			r.Why = evm.WhyReverted(ctx, p.node, receipt, p.Name, p.market.Token)
			return false
		}
	}
	if err != nil {
		r.Error = err.Error()
		return false
	}
	return true
}

// Finish adds what the wallet holds, its worth and the fork's clock.
func (p *Session) Finish(ctx context.Context, r *Result) {
	r.Symbol = p.Info.Symbol
	held, err := p.held(ctx)
	if err != nil {
		held = new(big.Int)
	}
	r.Held = p.tokens(held)
	if held.Sign() > 0 {
		if q := p.market.Quote(ctx, p.node, held, false); q != nil {
			r.Worth = evm.Units(q, 18)
		}
	}
	if h, err := p.node.Client.HeaderByNumber(ctx, nil); err == nil {
		r.Clock = time.Unix(int64(h.Time), 0).UTC().Format("2006-01-02 15:04:05") + " UTC"
	}
}

func (p *Session) held(ctx context.Context) (*big.Int, error) {
	return evm.CallBig(ctx, p.node, p.market.Token, "balanceOf", p.wallet)
}

// Name labels an address for people: the wallet, the token, the pool, the router, the owner.
func (p *Session) Name(a common.Address) string {
	switch a {
	case p.wallet:
		return "your wallet"
	case p.market.Token:
		return "the token"
	case common.Address{}:
		return "0x0 (burn)"
	case common.HexToAddress("0x000000000000000000000000000000000000dEaD"):
		return "0x…dEaD (burn)"
	}
	if n := p.market.Name(a); n != "" {
		return n
	}
	if p.Info.Owner != "" && a == p.owner {
		return "the owner " + a.Hex()
	}
	return a.Hex()
}

func (p *Session) tokens(v *big.Int) string { return evm.Units(v, p.Info.Decimals) }
