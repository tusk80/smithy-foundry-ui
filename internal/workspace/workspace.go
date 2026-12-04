// Package workspace is one fork and everything done on it: the token the trade lab opened, the
// contracts the contract panel loaded, and one undo history for both, because a snapshot
// reverted on Anvil also drops every later one.
package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
	"github.com/tusk80/smithy-foundry-ui/internal/lab"
	"github.com/tusk80/smithy-foundry-ui/internal/steps"
)

// Entry is one thing done on the fork that can be undone.
type Entry struct {
	Kind string             `json:"kind"` // "lab", "call" or "fork"
	Lab  *lab.Result        `json:"lab,omitempty"`
	Call *contract.TxResult `json:"call,omitempty"`
	Fork *Change            `json:"fork,omitempty"` // a fork tool: a balance, storage, code, the clock, a state file
	mark string
}

// Label names an entry in a sentence.
func (e Entry) Label() string {
	switch {
	case e.Lab != nil:
		return e.Lab.Step
	case e.Fork != nil:
		return e.Fork.Label
	}
	return e.Call.Label
}

// Fork is what the page shows about the fork itself.
type Fork struct {
	Chain  chains.Chain `json:"chain"`
	Block  uint64       `json:"block"`
	RPC    string       `json:"rpc"`    // host only
	Caller string       `json:"caller"` // the default test wallet for contract calls
}

// Workspace owns one Anvil fork. Its methods are safe to call from several requests; they run
// one at a time.
type Workspace struct {
	Fork Fork
	Book *contract.Book

	mu      sync.Mutex
	node    *anvil.Node
	start   string
	entries []Entry
	lab     *lab.Session
}

// ParseError is a line of steps that does not read; nothing in it ran.
type ParseError struct{ Err error }

func (e *ParseError) Error() string { return e.Err.Error() }
func (e *ParseError) Unwrap() error { return e.Err }

// ErrNoToken means a trade step was asked for before a token was opened.
var ErrNoToken = errors.New("open a token in the trade lab first")

// caller is the default wallet for contract calls: Anvil's first test account, impersonated.
var caller = common.HexToAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")

// New forks rpc with Anvil and returns an empty workspace. With a nil chain, the chain is the one
// the RPC serves: its preset if Smithy has one, or a chain with no exchanges.
func New(ctx context.Context, anvilBin string, c *chains.Chain, rpc, host string, block uint64, book *contract.Book) (*Workspace, error) {
	node, err := anvil.Spawn(ctx, anvilBin, rpc, block)
	if err != nil {
		return nil, err
	}
	if c == nil {
		id, err := node.Client.ChainID(ctx)
		if err != nil {
			node.Close()
			return nil, fmt.Errorf("ask the fork for its chain ID: %w", err)
		}
		found := chains.ForID(id.Int64())
		c = &found
	}
	w, err := Attach(ctx, node, *c, host, book)
	if err != nil {
		node.Close()
		return nil, err
	}
	return w, nil
}

// Attach builds a workspace on a running node of chain c.
func Attach(ctx context.Context, node *anvil.Node, c chains.Chain, host string, book *contract.Book) (*Workspace, error) {
	id, err := node.Client.ChainID(ctx)
	if err != nil {
		return nil, err
	}
	if id.Int64() != c.ID {
		return nil, &WrongChainError{Got: id.Int64(), Want: c}
	}
	w := &Workspace{node: node, Book: book, Fork: Fork{Chain: c, RPC: host, Caller: caller.Hex()}}
	if b, err := node.Client.BlockNumber(ctx); err == nil {
		w.Fork.Block = b
	}
	if err := node.SetBalance(ctx, caller, evm.Ether(1000)); err != nil {
		return nil, err
	}
	if w.start, err = node.Snapshot(ctx); err != nil {
		return nil, fmt.Errorf("snapshot the fork: %w", err)
	}
	return w, nil
}

// WrongChainError is an RPC that serves another chain than the one picked.
type WrongChainError struct {
	Got  int64
	Want chains.Chain
}

func (e *WrongChainError) Error() string {
	return fmt.Sprintf("that RPC serves chain %d, not %s (%d)", e.Got, e.Want.Name, e.Want.ID)
}

// Node is the fork.
func (w *Workspace) Node() *anvil.Node { return w.node }

// Close kills the fork.
func (w *Workspace) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.node.Close()
}

// Lab is the open token session, or nil.
func (w *Workspace) Lab() *lab.Session {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.lab
}

// History is everything still on the fork, oldest first.
func (w *Workspace) History() []Entry {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]Entry{}, w.entries...)
}

// OpenToken starts the trade lab on token in one of its pools (the deepest when pool is the zero
// address), on the fork as it is now. The history carries on: earlier steps stay undoable, and
// each lab result names its own token.
func (w *Workspace) OpenToken(ctx context.Context, token, pool common.Address) (*lab.Session, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	s, err := lab.Open(ctx, w.node, w.Fork.Chain, token, pool)
	if err != nil {
		return nil, err
	}
	w.lab = s
	return s, nil
}

// rewind goes back to the first block and forgets the history. Call with mu held.
func (w *Workspace) rewind(ctx context.Context) error {
	if err := w.node.Revert(ctx, w.start); err != nil {
		return fmt.Errorf("rewind the fork: %w", err)
	}
	var err error
	if w.start, err = w.node.Snapshot(ctx); err != nil { // a revert uses its snapshot up
		return err
	}
	w.entries = nil
	return nil
}

// Steps runs a line of the trade lab's step language. A failed trade does not stop the steps
// after it, since what a token does next is the point.
func (w *Workspace) Steps(ctx context.Context, line string) ([]lab.Result, error) {
	list, err := steps.Parse(line)
	if err != nil {
		return nil, &ParseError{err}
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []lab.Result
	for _, st := range list {
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		out = append(out, w.step(ctx, st))
	}
	return out, nil
}

func (w *Workspace) step(ctx context.Context, st steps.Step) lab.Result {
	r := lab.Result{Step: st.Text, Kind: st.Kind}
	switch st.Kind {
	case steps.KindUndo:
		if label, err := w.undo(ctx); err != nil {
			r.Error = err.Error()
		} else {
			r.OK, r.Note = true, "undid "+label
		}
	case steps.KindReset:
		if err := w.rewind(ctx); err != nil {
			r.Error = "the fork could not be rewound to the start: " + err.Error()
		} else {
			r.OK, r.Note = true, "back to the fork's first block"
		}
	case steps.KindStatus:
		r.OK = true
	case steps.KindWait:
		if w.lab == nil { // waiting needs no token
			mark, err := w.node.Snapshot(ctx)
			if err != nil {
				r.Error = "could not snapshot the fork, so the step did not run"
				return r
			}
			if err := w.node.Warp(ctx, st.Seconds); err != nil {
				r.Error = "could not move the clock: " + err.Error()
				return r
			}
			r.OK = true
			if h, err := w.node.Client.HeaderByNumber(ctx, nil); err == nil {
				r.Clock = time.Unix(int64(h.Time), 0).UTC().Format("2006-01-02 15:04:05") + " UTC"
			}
			w.entries = append(w.entries, Entry{Kind: "lab", Lab: &r, mark: mark})
			return r
		}
		fallthrough
	default:
		if w.lab == nil {
			r.Error = ErrNoToken.Error()
			return r
		}
		mark, err := w.node.Snapshot(ctx)
		if err != nil {
			r.Error = "could not snapshot the fork, so the step did not run"
			return r
		}
		r = w.lab.Run(ctx, st)
		w.entries = append(w.entries, Entry{Kind: "lab", Lab: &r, mark: mark})
		return r
	}
	if w.lab != nil {
		w.lab.Finish(ctx, &r)
	}
	return r
}

// Undo takes back the last entry, whichever panel made it.
func (w *Workspace) Undo(ctx context.Context) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.undo(ctx)
}

func (w *Workspace) undo(ctx context.Context) (string, error) {
	if len(w.entries) == 0 {
		return "", errors.New("nothing to undo")
	}
	last := w.entries[len(w.entries)-1]
	if err := w.node.Revert(ctx, last.mark); err != nil {
		return "", errors.New("the fork could not be rewound; reset to start over")
	}
	w.entries = w.entries[:len(w.entries)-1]
	return last.Label(), nil
}

// Reset goes back to the fork's first block (keeping the open token, if any).
func (w *Workspace) Reset(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rewind(ctx)
}

// Load reads a contract's interface for the contract panel.
func (w *Workspace) Load(ctx context.Context, addr common.Address, opt contract.LoadOptions) (*contract.Info, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Book.Load(ctx, w.node, w.Fork.Chain.ID, addr, opt)
}

// Read runs a function without a transaction.
func (w *Workspace) Read(ctx context.Context, req contract.Request) (contract.ReadResult, error) {
	p, err := w.Book.Prepare(req)
	if err != nil {
		return contract.ReadResult{}, err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Book.Read(ctx, w.node, p), nil
}

// Send runs a function as a transaction from any address, and records it so it can be undone.
func (w *Workspace) Send(ctx context.Context, req contract.Request) (*contract.TxResult, error) {
	p, err := w.Book.Prepare(req)
	if err != nil {
		return nil, err
	}
	return w.send(ctx, p)
}

// Deploy creates a contract built from the user's code, and records it so it can be undone.
func (w *Workspace) Deploy(ctx context.Context, c *contract.Built, args []json.RawMessage, from, value string) (*contract.TxResult, error) {
	p, err := w.Book.PrepareDeploy(c, args, from, value)
	if err != nil {
		return nil, err
	}
	return w.send(ctx, p)
}

func (w *Workspace) send(ctx context.Context, p *contract.Prepared) (*contract.TxResult, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	mark, err := w.node.Snapshot(ctx)
	if err != nil {
		return nil, fmt.Errorf("snapshot the fork: %w", err)
	}
	r := w.Book.Send(ctx, w.node, p, w.name)
	if r.Error != "" && r.TxHash == "" { // never sent: nothing to undo
		w.node.Revert(ctx, mark)
		return r, nil
	}
	w.entries = append(w.entries, Entry{Kind: "call", Call: r, mark: mark})
	return r, nil
}

// name labels addresses the workspace knows: the lab's, the chain's, the default caller.
func (w *Workspace) name(a common.Address) string {
	switch a {
	case caller:
		return "test wallet"
	case common.Address{}:
		return "0x0 (burn)"
	}
	if w.lab != nil {
		if n := w.lab.Name(a); n != a.Hex() {
			return n
		}
	}
	c := w.Fork.Chain
	for _, d := range c.DEXes {
		if a == d.Router {
			return d.Name + " router"
		}
	}
	if coin, ok := c.Coin(a); ok {
		return coin.Symbol
	}
	return ""
}
