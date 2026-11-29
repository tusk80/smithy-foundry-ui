package workspace

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// DumpState is the fork's state as Anvil saves it (anvil_dumpState): every account the fork has
// touched or changed, with its code, storage and balance, and the blocks mined on it. It is plain
// JSON, the format `anvil --load-state` reads.
func (w *Workspace) DumpState(ctx context.Context) ([]byte, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	var dump hexutil.Bytes
	if err := w.node.RPC.CallContext(ctx, &dump, "anvil_dumpState"); err != nil {
		return nil, fmt.Errorf("dump the fork's state: %w", err)
	}
	return gunzip(dump)
}

// gunzip returns b unzipped, or b itself when it is not gzip.
func gunzip(b []byte) ([]byte, error) {
	if len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		return b, nil
	}
	r, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// LoadState loads a state file saved by DumpState or by `anvil --dump-state`, plain or gzipped,
// over the fork: the accounts in it take the code, storage and balances it holds, and every other
// account stays as it is. Undo takes it back like any other step.
func (w *Workspace) LoadState(ctx context.Context, file []byte, name string) (*Change, error) {
	raw, err := gunzip(file)
	if err != nil {
		return nil, fmt.Errorf("%s is not a state file: %w", name, err)
	}
	var state struct {
		Accounts map[common.Address]json.RawMessage `json:"accounts"`
		Block    *struct {
			Number hexutil.Big `json:"number"`
		} `json:"block"`
	}
	if err := json.Unmarshal(raw, &state); err != nil || state.Accounts == nil {
		return nil, fmt.Errorf("%s is not an Anvil state file: it should be JSON with an \"accounts\" object", name)
	}
	var zipped bytes.Buffer
	zw := gzip.NewWriter(&zipped)
	zw.Write(raw)
	zw.Close()
	return w.apply(ctx, func() (*Change, error) {
		var ok bool
		if err := w.node.RPC.CallContext(ctx, &ok, "anvil_loadState", hexutil.Bytes(zipped.Bytes())); err != nil {
			return nil, fmt.Errorf("Anvil refused the state file: %w", err)
		}
		if !ok {
			return nil, errors.New("Anvil refused the state file")
		}
		lines := []string{fmt.Sprintf("%d accounts took the code, storage and balances saved in it", len(state.Accounts))}
		if state.Block != nil {
			lines = append(lines, fmt.Sprintf("it was saved at block %s", (*big.Int)(&state.Block.Number)))
		}
		return &Change{Label: "loaded " + name, Lines: lines}, nil
	})
}

// Blocks is what has been mined on the fork since it started, newest first.
type Blocks struct {
	Start   uint64      `json:"start"` // the fork's first block
	Head    uint64      `json:"head"`
	Clock   string      `json:"clock"`
	Blocks  []BlockInfo `json:"blocks"`  // the blocks with transactions
	Scanned uint64      `json:"scanned"` // how many of the newest blocks were read
	More    bool        `json:"more"`    // older blocks were not read
}

// BlockInfo is one block mined on the fork.
type BlockInfo struct {
	Number uint64   `json:"number"`
	Time   string   `json:"time"`
	Txs    []TxInfo `json:"txs"`
}

// TxInfo is one transaction mined on the fork.
type TxInfo struct {
	Hash     string `json:"hash"`
	From     string `json:"from"`
	FromName string `json:"from_name,omitempty"`
	To       string `json:"to,omitempty"` // "" for a contract creation
	ToName   string `json:"to_name,omitempty"`
	Created  string `json:"created,omitempty"` // the contract a creation made
	Function string `json:"function,omitempty"`
	Selector string `json:"selector,omitempty"`
	Value    string `json:"value,omitempty"` // in the native coin
	OK       bool   `json:"ok"`
	Gas      uint64 `json:"gas"`
}

// maxScan caps how many blocks one listing reads: a long wait mines many empty blocks.
const maxScan = 2000

// ListBlocks reads the blocks mined on the fork, newest first, and keeps those with transactions.
func (w *Workspace) ListBlocks(ctx context.Context) (Blocks, error) {
	w.mu.Lock()
	out, err := w.readBlocks(ctx)
	w.mu.Unlock()
	if err != nil {
		return Blocks{}, err
	}
	// Name the functions called once the fork is free again: it may ask a signature database.
	var txs []*TxInfo
	var to []common.Address
	var sels []string
	for i := range out.Blocks {
		for j := range out.Blocks[i].Txs {
			tx := &out.Blocks[i].Txs[j]
			if tx.Selector != "" {
				txs, to, sels = append(txs, tx), append(to, common.HexToAddress(tx.To)), append(sels, tx.Selector)
			}
		}
	}
	for i, name := range w.Book.FuncNames(ctx, to, sels) {
		txs[i].Function = name
	}
	return out, nil
}

// readBlocks reads the blocks with transactions. Call with mu held.
func (w *Workspace) readBlocks(ctx context.Context) (Blocks, error) {
	head, now, err := clock(ctx, w.node)
	if err != nil {
		return Blocks{}, err
	}
	out := Blocks{Start: w.Fork.Block, Head: head, Clock: stamp(now), Blocks: []BlockInfo{}}
	type rawTx struct {
		Hash  common.Hash     `json:"hash"`
		From  common.Address  `json:"from"`
		To    *common.Address `json:"to"`
		Value hexutil.Big     `json:"value"`
		Input hexutil.Bytes   `json:"input"`
	}
	for n := head; n > w.Fork.Block; n-- {
		if out.Scanned == maxScan {
			out.More = true
			break
		}
		out.Scanned++
		var b struct {
			Timestamp    hexutil.Uint64 `json:"timestamp"`
			Transactions []rawTx        `json:"transactions"`
		}
		if err := w.node.RPC.CallContext(ctx, &b, "eth_getBlockByNumber", hexutil.Uint64(n), true); err != nil {
			return Blocks{}, err
		}
		if len(b.Transactions) == 0 {
			continue
		}
		info := BlockInfo{Number: n, Time: stamp(time.Unix(int64(b.Timestamp), 0).UTC())}
		for _, t := range b.Transactions {
			tx := TxInfo{Hash: t.Hash.Hex(), From: t.From.Hex(), FromName: w.name(t.From)}
			if v := (*big.Int)(&t.Value); v.Sign() > 0 {
				tx.Value = evm.Units(v, 18)
			}
			if r, err := w.node.Client.TransactionReceipt(ctx, t.Hash); err == nil {
				tx.OK, tx.Gas = r.Status == 1, r.GasUsed
				if t.To == nil {
					tx.Created = r.ContractAddress.Hex()
				}
			}
			if t.To != nil {
				tx.To, tx.ToName = t.To.Hex(), w.name(*t.To)
				if tx.ToName == "" {
					tx.ToName = w.Book.Name(*t.To)
				}
				if len(t.Input) >= 4 {
					tx.Selector = hexutil.Encode(t.Input[:4])
				}
			}
			info.Txs = append(info.Txs, tx)
		}
		out.Blocks = append(out.Blocks, info)
	}
	return out, nil
}
