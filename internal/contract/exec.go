package contract

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Request is one function call from the page.
type Request struct {
	Address   string            `json:"address"`
	Selector  string            `json:"selector"`  // a loaded function, or "" with Data
	Signature string            `json:"signature"` // optional: names an unnamed selector, e.g. "setFee(uint256)"
	Args      []json.RawMessage `json:"args"`
	Data      string            `json:"data"`  // raw calldata, used when Selector and Signature are empty
	From      string            `json:"from"`  // the caller; impersonated
	Value     string            `json:"value"` // native coin to send, in whole units ("0.1")
}

// Prepared is a request checked and encoded.
type Prepared struct {
	To, From common.Address
	Value    *big.Int
	Data     []byte
	Method   *abi.Method // nil for raw calldata
	Label    string      // "setSellFee(100)"
	Create   *Built      // set when this deploys a contract built from the user's code; To is then unused
}

// coins reads an amount of the native coin in whole units ("0.1") into wei; empty is zero.
func coins(v string) (*big.Int, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "0" {
		return new(big.Int), nil
	}
	amt, ok := new(big.Rat).SetString(v)
	if !ok || amt.Sign() < 0 {
		return nil, fmt.Errorf("value %q is not an amount", v)
	}
	wei := new(big.Rat).Mul(amt, new(big.Rat).SetInt(evm.Ether(1)))
	return new(big.Int).Quo(wei.Num(), wei.Denom()), nil
}

// Prepare checks a request and builds its calldata.
func (b *Book) Prepare(r Request) (*Prepared, error) {
	if !common.IsHexAddress(r.Address) {
		return nil, errors.New("the contract must be a 0x address")
	}
	if !common.IsHexAddress(r.From) {
		return nil, errors.New("the caller must be a 0x address")
	}
	p := &Prepared{To: common.HexToAddress(r.Address), From: common.HexToAddress(r.From)}
	var err error
	if p.Value, err = coins(r.Value); err != nil {
		return nil, err
	}
	if r.Selector == "" && r.Signature == "" {
		data, err := hexutil.Decode(strings.TrimSpace(r.Data))
		if err != nil {
			return nil, errors.New("raw calldata must be 0x hex")
		}
		p.Data, p.Label = data, "raw call "+shortHex(data)
		return p, nil
	}
	m, err := b.method(p.To, r.Selector, r.Signature)
	if err != nil {
		return nil, err
	}
	if p.Data, err = Pack(m, r.Args, p.From); err != nil {
		return nil, err
	}
	p.Method = &m
	var args []string
	for _, a := range r.Args {
		s, err := scalarText(a)
		if err != nil {
			s = string(a)
		}
		args = append(args, s)
	}
	p.Label = m.RawName + "(" + strings.Join(args, ", ") + ")"
	return p, nil
}

func shortHex(b []byte) string {
	h := hexutil.Encode(b)
	if len(h) > 14 {
		return h[:10] + "…"
	}
	return h
}

// ReadResult is what an eth_call returned.
type ReadResult struct {
	OK      bool    `json:"ok"`
	Outputs []Value `json:"outputs,omitempty"`
	Raw     string  `json:"raw,omitempty"`
	Reason  string  `json:"reason,omitempty"` // why it reverted
	Error   string  `json:"error,omitempty"`
}

// Read runs the call without a transaction: nothing on the fork changes.
func (b *Book) Read(ctx context.Context, n *anvil.Node, p *Prepared) ReadResult {
	var out hexutil.Bytes
	msg := map[string]any{"from": p.From, "to": p.To, "data": hexutil.Bytes(p.Data)}
	if p.Value.Sign() > 0 {
		msg["value"] = (*hexutil.Big)(p.Value)
	}
	err := n.RPC.CallContext(ctx, &out, "eth_call", msg, "latest")
	if err != nil {
		var de rpc.DataError
		if errors.As(err, &de) {
			data, _ := hexutil.Decode(fmt.Sprint(de.ErrorData()))
			reason := b.revertReason(ctx, data)
			if reason == "" {
				reason = de.Error()
			}
			return ReadResult{Reason: reason}
		}
		return ReadResult{Error: err.Error()}
	}
	r := ReadResult{OK: true, Raw: hexutil.Encode(out)}
	if p.Method != nil && len(p.Method.Outputs) > 0 {
		if vals, err := Values(p.Method.Outputs, out); err == nil {
			r.Outputs = vals
			return r
		}
	}
	r.Outputs = Words(out)
	return r
}

// TxResult is a transaction on the fork and everything it did.
type TxResult struct {
	Label    string          `json:"label"`
	To       string          `json:"to"`
	ToName   string          `json:"to_name,omitempty"`
	From     string          `json:"from"`
	FromName string          `json:"from_name,omitempty"`
	Value    string          `json:"value,omitempty"`
	OK       bool            `json:"ok"`
	Reverted bool            `json:"reverted,omitempty"`
	Reason   string          `json:"reason,omitempty"` // the revert, decoded, and where
	Error    string          `json:"error,omitempty"`
	Gas      uint64          `json:"gas,omitempty"`
	TxHash   string          `json:"tx,omitempty"`
	Outputs  []Value         `json:"outputs,omitempty"`
	Events   []Event         `json:"events"`
	Trace    *Frame          `json:"trace,omitempty"`
	Tokens   []TokenChange   `json:"tokens"`
	Coins    []CoinChange    `json:"coins"`
	Storage  []StorageChange `json:"storage"`
	Notes    []string        `json:"notes,omitempty"` // what could not be read
}

// Event is one decoded log.
type Event struct {
	Address     string   `json:"address"`
	AddressName string   `json:"address_name,omitempty"`
	Name        string   `json:"name"` // "" when unknown
	Signature   string   `json:"signature,omitempty"`
	Args        []Value  `json:"args,omitempty"`
	Topics      []string `json:"topics,omitempty"` // raw, when it could not be decoded
	Data        string   `json:"data,omitempty"`
}

// Frame is one call in the transaction's call tree.
type Frame struct {
	Type     string  `json:"type"` // CALL, DELEGATECALL, STATICCALL, CREATE...
	From     string  `json:"from"`
	To       string  `json:"to"`
	ToName   string  `json:"to_name,omitempty"`
	Value    string  `json:"value,omitempty"`
	Function string  `json:"function"` // "transfer" or the selector
	Guessed  bool    `json:"guessed,omitempty"`
	Args     []Value `json:"args,omitempty"`
	Outputs  []Value `json:"outputs,omitempty"`
	Error    string  `json:"error,omitempty"`
	Reason   string  `json:"reason,omitempty"`
	Gas      uint64  `json:"gas"`
	Calls    []Frame `json:"calls,omitempty"`
}

// TokenChange is an ERC-20 balance change, summed from Transfer events.
type TokenChange struct {
	Token   string `json:"token"`
	Symbol  string `json:"symbol,omitempty"`
	Holder  string `json:"holder"`
	Name    string `json:"name,omitempty"`
	Delta   string `json:"delta"` // signed, in whole tokens
	RawUnit bool   `json:"raw_unit,omitempty"`
}

// CoinChange is a change of an address's native coin balance.
type CoinChange struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	Before  string `json:"before"`
	After   string `json:"after"`
	Delta   string `json:"delta"`
}

// StorageChange is one storage slot the transaction wrote.
type StorageChange struct {
	Address string `json:"address"`
	Name    string `json:"name,omitempty"`
	Slot    string `json:"slot"`
	Before  string `json:"before"`
	After   string `json:"after"`
}

// Namer labels addresses for people ("your wallet", "the pair"); "" when it has no label.
type Namer func(common.Address) string

// Send runs p as a transaction from p.From (impersonated) and reads back everything it did.
// The caller snapshots the fork first so the transaction can be undone.
func (b *Book) Send(ctx context.Context, n *anvil.Node, p *Prepared, name Namer) *TxResult {
	label := func(a common.Address) string {
		if s := name(a); s != "" {
			return s
		}
		return b.Name(a)
	}
	r := &TxResult{
		Label: p.Label, To: p.To.Hex(), ToName: label(p.To), From: p.From.Hex(), FromName: label(p.From),
		Events: []Event{}, Tokens: []TokenChange{}, Coins: []CoinChange{}, Storage: []StorageChange{},
	}
	if p.Create != nil {
		r.To, r.ToName = "", "a new "+p.Create.Name
	}
	if p.Value.Sign() > 0 {
		r.Value = evm.Units(p.Value, 18)
	}
	// The caller pays gas; top it up so a call is never refused for want of coin.
	if bal, err := n.Client.BalanceAt(ctx, p.From, nil); err == nil {
		need := new(big.Int).Add(p.Value, evm.Ether(1))
		if bal.Cmp(need) < 0 {
			n.SetBalance(ctx, p.From, new(big.Int).Add(need, evm.Ether(10)))
		}
	}
	var receipt *types.Receipt
	var err error
	if p.Create != nil {
		receipt, err = n.Create(ctx, p.From, p.Value, p.Data)
	} else {
		receipt, err = n.Send(ctx, p.From, p.To, p.Value, p.Data)
	}
	if err != nil {
		r.Error = err.Error()
		return r
	}
	r.Gas, r.TxHash = receipt.GasUsed, receipt.TxHash.Hex()
	r.OK = receipt.Status == types.ReceiptStatusSuccessful
	r.Reverted = !r.OK
	if p.Create != nil && r.OK {
		// Remember the build's ABI, so the contract panel opens the new contract with it.
		b.Remember(receipt.ContractAddress, p.Create)
		r.To, r.ToName = receipt.ContractAddress.Hex(), p.Create.Name
	}

	var root callFrame
	if err := n.RPC.CallContext(ctx, &root, "debug_traceTransaction", receipt.TxHash, map[string]any{"tracer": "callTracer"}); err != nil {
		r.Notes = append(r.Notes, "the call tree could not be read: "+err.Error())
	} else {
		b.nameSelectors(ctx, &root)
		f := b.frame(ctx, root, label, 0)
		r.Trace = &f
		if r.OK && p.Method != nil && len(p.Method.Outputs) > 0 {
			if vals, err := Values(p.Method.Outputs, root.Output); err == nil {
				r.Outputs = vals
			}
		}
		if r.Reverted {
			r.Reason = b.whereReverted(ctx, root, label)
		}
	}
	r.Events = b.events(ctx, receipt.Logs, label)
	r.Tokens = b.tokenChanges(ctx, n, r.Events, label)
	if err := b.stateChanges(ctx, n, receipt.TxHash, r, label); err != nil {
		r.Notes = append(r.Notes, "state changes could not be read: "+err.Error())
	}
	return r
}

// callFrame is geth's callTracer output, which Anvil serves for its own transactions.
type callFrame struct {
	Type    string         `json:"type"`
	From    common.Address `json:"from"`
	To      common.Address `json:"to"`
	Value   *hexutil.Big   `json:"value"`
	Gas     hexutil.Uint64 `json:"gasUsed"`
	Input   hexutil.Bytes  `json:"input"`
	Output  hexutil.Bytes  `json:"output"`
	Error   string         `json:"error"`
	Revert  string         `json:"revertReason"`
	Calls   []callFrame    `json:"calls"`
	guessed map[string]string
}

// nameSelectors looks up, in one request, every selector in the tree that no loaded ABI names.
func (b *Book) nameSelectors(ctx context.Context, root *callFrame) {
	var ask []string
	var walk func(f *callFrame)
	walk = func(f *callFrame) {
		if len(f.Input) >= 4 {
			sel := fmt.Sprintf("0x%x", []byte(f.Input[:4]))
			if _, ok := b.knownMethod(f.To, sel); !ok {
				ask = append(ask, sel)
			}
		}
		for i := range f.Calls {
			walk(&f.Calls[i])
		}
	}
	walk(root)
	root.guessed = b.Sigs.Funcs(ctx, ask)
}

const maxFrames = 400

func (b *Book) frame(ctx context.Context, c callFrame, label func(common.Address) string, count int) Frame {
	f := Frame{Type: c.Type, From: c.From.Hex(), To: c.To.Hex(), ToName: label(c.To), Gas: uint64(c.Gas), Error: c.Error}
	if c.Value != nil && c.Value.ToInt().Sign() > 0 {
		f.Value = evm.Units(c.Value.ToInt(), 18)
	}
	if c.Error != "" {
		f.Reason = b.revertReason(ctx, c.Output)
		if f.Reason == "" && c.Revert != "" {
			f.Reason = `"` + c.Revert + `"`
		}
	}
	switch {
	case strings.HasPrefix(c.Type, "CREATE"):
		f.Function = "create"
	case len(c.Input) < 4:
		f.Function = "receive"
		if len(c.Input) > 0 {
			f.Function = "fallback"
		}
	default:
		sel := fmt.Sprintf("0x%x", []byte(c.Input[:4]))
		m, ok := b.knownMethod(c.To, sel)
		if !ok {
			if sig, found := c.guessed[sel]; found {
				if mm, err := methodFromSig(sig); err == nil {
					m, ok, f.Guessed = mm, true, true
				}
			} else if sig, found := knownFuncs[sel]; found {
				if mm, err := methodFromSig(sig); err == nil {
					m, ok, f.Guessed = mm, true, true
				}
			}
		}
		if ok {
			f.Function = m.RawName
			if vals, err := Values(m.Inputs, c.Input[4:]); err == nil {
				f.Args = vals
			}
			if c.Error == "" && len(m.Outputs) > 0 {
				if vals, err := Values(m.Outputs, c.Output); err == nil {
					f.Outputs = vals
				}
			}
		} else {
			f.Function = sel
		}
	}
	for _, sub := range c.Calls {
		if count++; count > maxFrames {
			break
		}
		sub.guessed = c.guessed
		f.Calls = append(f.Calls, b.frame(ctx, sub, label, count))
	}
	return f
}

// whereReverted names the first contract that refused and why.
func (b *Book) whereReverted(ctx context.Context, f callFrame, label func(common.Address) string) string {
	for {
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
	who := label(f.To)
	if who == "" {
		who = f.To.Hex()
	}
	reason := b.revertReason(ctx, f.Output)
	if reason == "" && f.Revert != "" {
		reason = `"` + f.Revert + `"`
	}
	if reason == "" && !strings.EqualFold(f.Error, "execution reverted") {
		reason = f.Error
	}
	if reason == "" {
		return "in " + who + ", with no reason given"
	}
	return "in " + who + ": " + reason
}

var (
	errorSel = common.FromHex("0x08c379a0") // Error(string)
	panicSel = common.FromHex("0x4e487b71") // Panic(uint256)
)

// revertReason decodes revert data: a require message, a panic code, or a custom error named
// by a loaded ABI or the signature database.
func (b *Book) revertReason(ctx context.Context, out []byte) string {
	if len(out) < 4 {
		return ""
	}
	sel := fmt.Sprintf("0x%x", out[:4])
	switch {
	case sel == "0x08c379a0":
		if v, err := (abi.Arguments{{Type: mustType("string")}}).UnpackValues(out[4:]); err == nil {
			return `"` + v[0].(string) + `"`
		}
	case sel == "0x4e487b71" && len(out) >= 36:
		return "panic 0x" + new(big.Int).SetBytes(out[4:36]).Text(16) + panicMeaning(new(big.Int).SetBytes(out[4:36]).Uint64())
	}
	if er, ok := b.knownError(sel); ok {
		return customError(er.Name, er.Inputs, out[4:])
	}
	if sig, ok := b.Sigs.Funcs(ctx, []string{sel})[sel]; ok {
		if m, err := methodFromSig(sig); err == nil {
			return customError(m.RawName, m.Inputs, out[4:]) + " (name from a signature database)"
		}
	}
	return "custom error " + sel
}

func customError(name string, args abi.Arguments, data []byte) string {
	vals, err := Values(args, data)
	if err != nil {
		return name + "(…)"
	}
	parts := make([]string, len(vals))
	for i, v := range vals {
		parts[i] = fmt.Sprint(v.Value)
	}
	return name + "(" + strings.Join(parts, ", ") + ")"
}

func panicMeaning(code uint64) string {
	switch code {
	case 0x01:
		return " (assert failed)"
	case 0x11:
		return " (arithmetic overflow or underflow)"
	case 0x12:
		return " (division by zero)"
	case 0x21:
		return " (bad enum value)"
	case 0x32:
		return " (array index out of bounds)"
	case 0x41:
		return " (out of memory)"
	case 0x51:
		return " (call to an empty function)"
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

// events decodes logs with the emitting contract's ABI, any loaded ABI, built-ins, or the
// signature database.
func (b *Book) events(ctx context.Context, logs []*types.Log, label func(common.Address) string) []Event {
	var ask []string
	for _, l := range logs {
		if len(l.Topics) > 0 {
			if _, ok := b.knownEvent(l.Address, l.Topics[0]); !ok {
				ask = append(ask, l.Topics[0].Hex())
			}
		}
	}
	names := b.Sigs.Events(ctx, ask)
	out := []Event{}
	for _, l := range logs {
		e := Event{Address: l.Address.Hex(), AddressName: label(l.Address)}
		if len(l.Topics) == 0 {
			e.Data = hexutil.Encode(l.Data)
			out = append(out, e)
			continue
		}
		ev, ok := b.knownEvent(l.Address, l.Topics[0])
		if !ok {
			if sig, found := names[strings.ToLower(l.Topics[0].Hex())]; found {
				if made, err := eventFromSig(sig, len(l.Topics)-1); err == nil {
					ev, ok = made, true
				}
			}
		}
		if ok {
			if args, err := decodeLog(ev, l); err == nil {
				e.Name, e.Signature, e.Args = ev.RawName, ev.Sig, args
				out = append(out, e)
				continue
			}
		}
		for _, t := range l.Topics {
			e.Topics = append(e.Topics, t.Hex())
		}
		e.Data = hexutil.Encode(l.Data)
		out = append(out, e)
	}
	return out
}

func decodeLog(ev abi.Event, l *types.Log) ([]Value, error) {
	var indexed abi.Arguments
	for _, in := range ev.Inputs {
		if in.Indexed {
			indexed = append(indexed, in)
		}
	}
	if len(indexed) != len(l.Topics)-1 {
		return nil, errors.New("topic count does not match")
	}
	vals, err := ev.Inputs.NonIndexed().UnpackValues(l.Data)
	if err != nil {
		return nil, err
	}
	topics := map[string]any{}
	if err := abi.ParseTopicsIntoMap(topics, indexedNamed(indexed), l.Topics[1:]); err != nil {
		return nil, err
	}
	var out []Value
	ti, di := 0, 0
	for i, in := range ev.Inputs {
		if in.Indexed {
			key := in.Name
			if key == "" {
				key = fmt.Sprintf("arg%d", i)
			}
			v := topics[key]
			if in.Type.T == abi.StringTy || in.Type.T == abi.BytesTy || in.Type.T == abi.SliceTy || in.Type.T == abi.TupleTy || in.Type.T == abi.ArrayTy {
				out = append(out, Value{Name: in.Name, Type: in.Type.String(), Value: l.Topics[1+ti].Hex() + " (hashed)"})
			} else {
				out = append(out, Value{Name: in.Name, Type: in.Type.String(), Value: display(in.Type, v)})
			}
			ti++
		} else {
			out = append(out, Value{Name: in.Name, Type: in.Type.String(), Value: display(in.Type, vals[di])})
			di++
		}
	}
	return out, nil
}

// indexedNamed gives unnamed indexed arguments the keys decodeLog reads them back by.
func indexedNamed(args abi.Arguments) abi.Arguments {
	out := make(abi.Arguments, len(args))
	for i, a := range args {
		out[i] = a
		if a.Name == "" {
			out[i].Name = fmt.Sprintf("arg%d", i)
		}
	}
	return out
}

// tokenChanges sums Transfer(address,address,uint256) events into balance changes per holder.
func (b *Book) tokenChanges(ctx context.Context, n *anvil.Node, events []Event, label func(common.Address) string) []TokenChange {
	type key struct{ token, holder string }
	sums := map[key]*big.Int{}
	var order []key
	add := func(k key, v *big.Int) {
		if sums[k] == nil {
			sums[k] = new(big.Int)
			order = append(order, k)
		}
		sums[k].Add(sums[k], v)
	}
	for _, e := range events {
		if e.Signature != "Transfer(address,address,uint256)" || len(e.Args) != 3 {
			continue
		}
		from, _ := e.Args[0].Value.(string)
		to, _ := e.Args[1].Value.(string)
		amt, ok := new(big.Int).SetString(fmt.Sprint(e.Args[2].Value), 10)
		if !ok || e.Args[2].Type != "uint256" {
			continue // an ERC-721 Transfer carries a token id, not an amount
		}
		add(key{e.Address, from}, new(big.Int).Neg(amt))
		add(key{e.Address, to}, amt)
	}
	out := []TokenChange{}
	for _, k := range order {
		if sums[k].Sign() == 0 {
			continue
		}
		c := TokenChange{Token: k.token, Holder: k.holder, Name: label(common.HexToAddress(k.holder))}
		if t := b.token(ctx, n, common.HexToAddress(k.token)); t != nil {
			c.Symbol, c.Delta = t.Symbol, signed(sums[k], t.Decimals)
		} else {
			c.Delta, c.RawUnit = sums[k].String(), true
		}
		out = append(out, c)
	}
	return out
}

func signed(v *big.Int, decimals int) string {
	if v.Sign() < 0 {
		return "-" + evm.Units(new(big.Int).Neg(v), decimals)
	}
	return "+" + evm.Units(v, decimals)
}

// account is one address in prestateTracer's diff mode.
type account struct {
	Balance *hexutil.Big                `json:"balance"`
	Storage map[common.Hash]common.Hash `json:"storage"`
}

// stateChanges reads coin and storage changes with prestateTracer in diff mode.
func (b *Book) stateChanges(ctx context.Context, n *anvil.Node, hash common.Hash, r *TxResult, label func(common.Address) string) error {
	var diff struct {
		Pre  map[common.Address]account `json:"pre"`
		Post map[common.Address]account `json:"post"`
	}
	err := n.RPC.CallContext(ctx, &diff, "debug_traceTransaction", hash, map[string]any{"tracer": "prestateTracer", "tracerConfig": map[string]any{"diffMode": true}})
	if err != nil {
		return err
	}
	addrs := map[common.Address]bool{}
	for a := range diff.Pre {
		addrs[a] = true
	}
	for a := range diff.Post {
		addrs[a] = true
	}
	sorted := make([]common.Address, 0, len(addrs))
	for a := range addrs {
		sorted = append(sorted, a)
	}
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Hex() < sorted[j].Hex() })
	for _, a := range sorted {
		pre, post := diff.Pre[a], diff.Post[a]
		if post.Balance != nil {
			before := new(big.Int)
			if pre.Balance != nil {
				before = pre.Balance.ToInt()
			}
			after := post.Balance.ToInt()
			if d := new(big.Int).Sub(after, before); d.Sign() != 0 {
				r.Coins = append(r.Coins, CoinChange{Address: a.Hex(), Name: label(a), Before: evm.Units(before, 18), After: evm.Units(after, 18), Delta: signed(d, 18)})
			}
		}
		slots := map[common.Hash]bool{}
		for s := range pre.Storage {
			slots[s] = true
		}
		for s := range post.Storage {
			slots[s] = true
		}
		keys := make([]common.Hash, 0, len(slots))
		for s := range slots {
			keys = append(keys, s)
		}
		sort.Slice(keys, func(i, j int) bool { return keys[i].Hex() < keys[j].Hex() })
		for _, s := range keys {
			// Diff mode leaves out unchanged slots; a slot cleared to zero is missing from post.
			before, after := pre.Storage[s], post.Storage[s]
			if before != after {
				r.Storage = append(r.Storage, StorageChange{Address: a.Hex(), Name: label(a), Slot: s.Hex(), Before: before.Hex(), After: after.Hex()})
			}
		}
	}
	return nil
}
