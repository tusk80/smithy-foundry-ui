// Package contract loads any contract's interface (from Sourcify, Etherscan, a pasted ABI, or
// guessed from its bytecode), resolves proxies, and runs its functions on the fork with every
// effect decoded: return values, events, the call tree, token, coin and storage changes.
package contract

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Param is one input or output, as the page builds a form field for it.
type Param struct {
	Name       string  `json:"name"`
	Type       string  `json:"type"`                 // canonical, e.g. "uint256", "(address,uint24)[]"
	Components []Param `json:"components,omitempty"` // a tuple's parts (for tuple arrays, the element's)
}

// Function is one callable entry of the contract.
type Function struct {
	Selector   string  `json:"selector"`
	Name       string  `json:"name"`      // "" when nothing names the selector
	Signature  string  `json:"signature"` // "transfer(address,uint256)"
	Inputs     []Param `json:"inputs"`
	Outputs    []Param `json:"outputs"`
	Mutability string  `json:"mutability"` // view, pure, nonpayable, payable; "unknown" when guessed
	Guessed    bool    `json:"guessed"`    // named by a signature database, not a verified ABI
	Proxy      bool    `json:"proxy"`      // the proxy's own function, not the implementation's
}

// Info is what the page shows about a loaded contract.
type Info struct {
	Address   string     `json:"address"`
	Name      string     `json:"name"`
	CodeSize  int        `json:"code_size"`
	Balance   string     `json:"balance"`
	Source    string     `json:"source"` // "Sourcify", "Etherscan", "pasted ABI", "bytecode"
	Notes     []string   `json:"notes"`  // what each source said
	Proxy     *Proxy     `json:"proxy,omitempty"`
	Owner     string     `json:"owner,omitempty"`
	Token     *Token     `json:"token,omitempty"`
	Functions []Function `json:"functions"`
	Unnamed   int        `json:"unnamed"` // selectors found in bytecode that nothing could name
}

// Token is the ERC-20 metadata, when the contract answers it.
type Token struct {
	Name     string `json:"name"`
	Symbol   string `json:"symbol"`
	Decimals int    `json:"decimals"`
}

// LoadOptions are the user's extras for one load.
type LoadOptions struct {
	EtherscanKey string // optional
	PastedABI    string // optional: overrides every source
	PastedFrom   string // optional: what the page calls the pasted ABI, such as "your build"
}

// Book remembers every contract loaded on a fork, so a call's trace and events can be decoded
// with each contract's own ABI.
type Book struct {
	Sources *Sources
	Sigs    *SigDB

	mu       sync.Mutex
	entries  map[common.Address]*entry
	decimals map[common.Address]*Token
	built    map[common.Address]*verified // contracts deployed from the user's own code
}

type entry struct {
	info    Info
	methods map[string]abi.Method // by selector
	events  map[common.Hash]abi.Event
	errors  map[string]abi.Error // by selector
}

// NewBook is a Book with the public sources.
func NewBook() *Book {
	return &Book{Sources: NewSources(), Sigs: NewSigDB()}
}

// Name is the contract name the book knows for a, or "".
func (b *Book) Name(a common.Address) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.entries[a]; e != nil {
		return e.info.Name
	}
	return ""
}

// Load reads addr's interface. It does not change the fork.
func (b *Book) Load(ctx context.Context, n *anvil.Node, chainID int64, addr common.Address, opt LoadOptions) (*Info, error) {
	code, err := n.Client.CodeAt(ctx, addr, nil)
	if err != nil {
		return nil, err
	}
	if len(code) == 0 {
		return nil, fmt.Errorf("%s has no code on this fork: it is a wallet, not a contract", addr.Hex())
	}
	e := &entry{methods: map[string]abi.Method{}, events: map[common.Hash]abi.Event{}, errors: map[string]abi.Error{}}
	info := &e.info
	info.Address, info.CodeSize = addr.Hex(), len(code)
	if bal, err := n.Client.BalanceAt(ctx, addr, nil); err == nil {
		info.Balance = evm.Units(bal, 18)
	}
	info.Proxy = FindProxy(ctx, n, addr, code)

	runs := addr // the address whose code runs: the implementation behind a proxy
	runsCode := code
	if info.Proxy != nil {
		runs = common.HexToAddress(info.Proxy.Implementation)
		if c, err := n.Client.CodeAt(ctx, runs, nil); err == nil {
			runsCode = c
		}
	}

	if opt.PastedABI != "" {
		v, err := Pasted(opt.PastedABI)
		if err != nil {
			return nil, err
		}
		if opt.PastedFrom != "" {
			v.From = opt.PastedFrom
		}
		e.add(v.ABI, false)
		info.Name, info.Source = v.Name, v.From
	} else if v := b.builtAt(addr); v != nil {
		e.add(v.ABI, false)
		info.Name, info.Source = v.Name, v.From
	} else {
		if info.Proxy != nil {
			if v := b.fetch(ctx, chainID, addr, opt, info, "the proxy"); v != nil {
				e.add(v.ABI, true)
			}
		}
		if v := b.fetch(ctx, chainID, runs, opt, info, ""); v != nil {
			e.add(v.ABI, false)
			info.Name, info.Source = v.Name, v.From
		}
	}
	if info.Source == "" {
		info.Source = "bytecode"
		b.guess(ctx, e, runsCode)
	}
	b.fill(ctx, n, addr, e)

	b.mu.Lock()
	if b.entries == nil {
		b.entries = map[common.Address]*entry{}
	}
	b.entries[addr] = e
	b.mu.Unlock()
	out := *info
	return &out, nil
}

// fetch tries Sourcify, then Etherscan, and notes what each said.
func (b *Book) fetch(ctx context.Context, chainID int64, a common.Address, opt LoadOptions, info *Info, what string) *verified {
	label := func(src, msg string) string {
		if what != "" {
			return src + " (" + what + "): " + msg
		}
		return src + ": " + msg
	}
	v, err := b.Sources.sourcify(ctx, chainID, a)
	if err == nil {
		info.Notes = append(info.Notes, label("Sourcify", "verified"))
		return v
	}
	info.Notes = append(info.Notes, label("Sourcify", reason(err)))
	if opt.EtherscanKey == "" {
		info.Notes = append(info.Notes, label("Etherscan", "skipped, no API key"))
		return nil
	}
	v, err = b.Sources.etherscan(ctx, chainID, a, opt.EtherscanKey)
	if err == nil {
		info.Notes = append(info.Notes, label("Etherscan", "verified"))
		return v
	}
	info.Notes = append(info.Notes, label("Etherscan", reason(err)))
	return nil
}

func reason(err error) string {
	if errors.Is(err, errNotVerified) {
		return "not verified"
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "timed out"
	}
	msg := err.Error()
	if i := strings.Index(msg, "://"); i >= 0 { // never quote a URL: an Etherscan one holds the key
		return "could not reach it"
	}
	return msg
}

// add merges a verified ABI; proxy marks the proxy's own functions.
func (e *entry) add(a abi.ABI, proxy bool) {
	for _, m := range a.Methods {
		sel := fmt.Sprintf("0x%x", m.ID)
		if _, ok := e.methods[sel]; ok {
			continue // the implementation's copy wins over the proxy's
		}
		e.methods[sel] = m
		e.info.Functions = append(e.info.Functions, function(m, false, proxy))
	}
	for _, ev := range a.Events {
		e.events[ev.ID] = ev
	}
	for _, er := range a.Errors {
		e.errors[fmt.Sprintf("0x%x", er.ID[:4])] = er
	}
}

// guess names the selectors in the bytecode with the signature database.
func (b *Book) guess(ctx context.Context, e *entry, code []byte) {
	sels := Selectors(code)
	names := b.Sigs.Funcs(ctx, sels)
	for _, sel := range sels {
		sig, ok := names[sel]
		if ok {
			if m, err := methodFromSig(sig); err == nil {
				e.methods[sel] = m
				e.info.Functions = append(e.info.Functions, function(m, true, false))
				continue
			}
		}
		e.info.Unnamed++
		e.info.Functions = append(e.info.Functions, Function{Selector: sel, Mutability: "unknown", Guessed: true, Inputs: []Param{}, Outputs: []Param{}})
	}
}

// fill reads the owner and token metadata, and sorts the functions: reads first, then by name.
func (b *Book) fill(ctx context.Context, n *anvil.Node, addr common.Address, e *entry) {
	info := &e.info
	for _, m := range []string{"owner", "getOwner"} {
		if _, ok := e.methods[Selector(m+"()")]; !ok {
			continue
		}
		if a, err := evm.CallAddr(ctx, n, addr, m); err == nil {
			info.Owner = a.Hex()
			break
		}
	}
	if _, ok := e.methods[Selector("decimals()")]; ok {
		info.Token = b.token(ctx, n, addr)
		if info.Name == "" && info.Token != nil {
			info.Name = info.Token.Name
		}
	}
	rank := func(f Function) int {
		switch {
		case f.Mutability == "view" || f.Mutability == "pure":
			return 0
		case f.Name != "":
			return 1
		}
		return 2
	}
	sort.SliceStable(info.Functions, func(i, j int) bool {
		a, c := info.Functions[i], info.Functions[j]
		if rank(a) != rank(c) {
			return rank(a) < rank(c)
		}
		if a.Name != c.Name {
			return a.Name < c.Name
		}
		return a.Selector < c.Selector
	})
}

// token reads (and remembers) an ERC-20's name, symbol and decimals; nil if it has no decimals().
func (b *Book) token(ctx context.Context, n *anvil.Node, a common.Address) *Token {
	b.mu.Lock()
	t, ok := b.decimals[a]
	b.mu.Unlock()
	if ok {
		return t
	}
	v, err := evm.Call(ctx, n, a, "decimals")
	if err == nil && len(v) == 1 {
		if d, ok := v[0].(uint8); ok && d <= 36 {
			t = &Token{Decimals: int(d)}
			if v, err := evm.Call(ctx, n, a, "symbol"); err == nil && len(v) == 1 {
				t.Symbol, _ = v[0].(string)
			}
			if v, err := evm.Call(ctx, n, a, "name"); err == nil && len(v) == 1 {
				t.Name, _ = v[0].(string)
			}
		}
	}
	b.mu.Lock()
	if b.decimals == nil {
		b.decimals = map[common.Address]*Token{}
	}
	b.decimals[a] = t
	b.mu.Unlock()
	return t
}

func function(m abi.Method, guessed, proxy bool) Function {
	f := Function{
		Selector: fmt.Sprintf("0x%x", m.ID), Name: m.RawName, Signature: m.Sig,
		Mutability: m.StateMutability, Guessed: guessed, Proxy: proxy,
		Inputs: params(m.Inputs), Outputs: params(m.Outputs),
	}
	if guessed && f.Mutability != "view" { // only commonViews come back as view from a bare signature
		f.Mutability = "unknown"
	}
	if f.Mutability == "" {
		f.Mutability = "nonpayable"
		if m.Payable {
			f.Mutability = "payable"
		} else if m.Constant {
			f.Mutability = "view"
		}
	}
	return f
}

func params(args abi.Arguments) []Param {
	out := make([]Param, 0, len(args))
	for _, a := range args {
		out = append(out, param(a.Name, a.Type))
	}
	return out
}

func param(name string, t abi.Type) Param {
	p := Param{Name: name, Type: t.String()}
	inner := t
	for inner.T == abi.SliceTy || inner.T == abi.ArrayTy {
		inner = *inner.Elem
	}
	if inner.T == abi.TupleTy {
		for i, e := range inner.TupleElems {
			p.Components = append(p.Components, param(inner.TupleRawNames[i], *e))
		}
	}
	return p
}

// method finds a function of a loaded contract by selector, or builds one from a signature
// the user typed for an unnamed selector.
func (b *Book) method(addr common.Address, selector, signature string) (abi.Method, error) {
	if signature != "" {
		m, err := methodFromSig(signature)
		if err != nil {
			return m, err
		}
		if selector != "" && fmt.Sprintf("0x%x", m.ID) != strings.ToLower(selector) {
			return m, fmt.Errorf("%s has selector 0x%x, not %s", m.Sig, m.ID, selector)
		}
		return m, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	e := b.entries[addr]
	if e == nil {
		return abi.Method{}, fmt.Errorf("load %s first", addr.Hex())
	}
	m, ok := e.methods[strings.ToLower(selector)]
	if !ok {
		return abi.Method{}, fmt.Errorf("%s has no known function %s: give its signature, or send raw calldata", addr.Hex(), selector)
	}
	return m, nil
}

// FuncNames names each call's function from the ABI loaded for its contract, else from the
// signature databases, in one lookup: "transfer(address,uint256)", or "" when unknown.
func (b *Book) FuncNames(ctx context.Context, to []common.Address, selectors []string) []string {
	out := make([]string, len(selectors))
	var ask []string
	for i, sel := range selectors {
		if m, ok := b.knownMethod(to[i], sel); ok {
			out[i] = m.Sig
		} else if sel != "" {
			ask = append(ask, sel)
		}
	}
	found := b.Sigs.Funcs(ctx, ask)
	for i, sel := range selectors {
		if out[i] == "" {
			out[i] = found[sel]
		}
	}
	return out
}

// lookups for decoding: a contract's own ABI first, then any loaded ABI, then built-ins.
func (b *Book) knownMethod(to common.Address, sel string) (abi.Method, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.entries[to]; e != nil {
		if m, ok := e.methods[sel]; ok {
			return m, true
		}
	}
	return abi.Method{}, false
}

func (b *Book) knownEvent(addr common.Address, topic common.Hash) (abi.Event, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if e := b.entries[addr]; e != nil {
		if ev, ok := e.events[topic]; ok {
			return ev, true
		}
	}
	for _, e := range b.entries {
		if ev, ok := e.events[topic]; ok {
			return ev, true
		}
	}
	// A contract built from the user's code, not loaded in the panel yet: just deployed, say.
	for _, v := range b.built {
		if ev, err := v.ABI.EventByID(topic); err == nil {
			return *ev, true
		}
	}
	return abi.Event{}, false
}

func (b *Book) knownError(sel string) (abi.Error, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, v := range b.built {
		for _, er := range v.ABI.Errors {
			if fmt.Sprintf("0x%x", er.ID[:4]) == sel {
				return er, true
			}
		}
	}
	for _, e := range b.entries {
		if er, ok := e.errors[sel]; ok {
			return er, true
		}
	}
	return abi.Error{}, false
}

// callMsg is an eth_call from any address.
func callMsg(from, to common.Address, data []byte) ethereum.CallMsg {
	return ethereum.CallMsg{From: from, To: &to, Data: data}
}
