// Package anvil starts and drives an Anvil fork: impersonated sends, snapshots, time travel.
package anvil

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math/big"
	"net"
	"os/exec"
	"strconv"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"
)

// Node is an Anvil node: one Smithy started (and kills on Close) or one already running.
type Node struct {
	RPC    *rpc.Client
	Client *ethclient.Client
	URL    string
	cmd    *exec.Cmd
	logs   *bytes.Buffer
}

// Spawn starts `anvil --fork-url forkURL` on a free local port and waits until it answers.
// forkBlock 0 forks at the head.
func Spawn(ctx context.Context, bin, forkURL string, forkBlock uint64) (*Node, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	args := []string{"--fork-url", forkURL, "--port", strconv.Itoa(port), "--host", "127.0.0.1", "--silent", "--no-rate-limit"}
	if forkBlock > 0 {
		args = append(args, "--fork-block-number", strconv.FormatUint(forkBlock, 10))
	}
	cmd := exec.Command(bin, args...)
	detach(cmd)
	logs := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = logs, logs
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start anvil (is Foundry installed and anvil on PATH?): %w", err)
	}
	n := &Node{URL: fmt.Sprintf("http://127.0.0.1:%d", port), cmd: cmd, logs: logs}
	ready, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	for {
		if err := n.dial(ready); err == nil {
			if _, err := n.Client.ChainID(ready); err == nil {
				return n, nil
			}
			n.RPC.Close()
		}
		if cmd.ProcessState != nil || ready.Err() != nil {
			n.Close()
			return nil, fmt.Errorf("anvil did not come up: %s", tail(logs.String()))
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// Attach uses an Anvil node that is already running, e.g. `anvil --fork-url ...` in another terminal.
func Attach(ctx context.Context, url string) (*Node, error) {
	n := &Node{URL: url}
	if err := n.dial(ctx); err != nil {
		return nil, err
	}
	var version string
	if err := n.RPC.CallContext(ctx, &version, "web3_clientVersion"); err != nil {
		return nil, fmt.Errorf("%s does not answer: %w", url, err)
	}
	if !bytes.Contains(bytes.ToLower([]byte(version)), []byte("anvil")) {
		return nil, fmt.Errorf("%s runs %q, not Anvil: Smithy needs Anvil's cheat codes", url, version)
	}
	return n, nil
}

func (n *Node) dial(ctx context.Context) error {
	c, err := rpc.DialContext(ctx, n.URL)
	if err != nil {
		return err
	}
	n.RPC, n.Client = c, ethclient.NewClient(c)
	return nil
}

// Close kills the node if Smithy started it. Safe to call twice.
func (n *Node) Close() {
	if n.RPC != nil {
		n.RPC.Close()
	}
	if n.cmd != nil && n.cmd.Process != nil {
		n.cmd.Process.Kill()
		n.cmd.Wait()
		n.cmd = nil
	}
}

// Send sends a transaction from any address (impersonated) with a fixed gas limit, so a call that
// reverts is mined and can be read rather than refused at gas estimation, and waits for it.
func (n *Node) Send(ctx context.Context, from, to common.Address, value *big.Int, data []byte) (*types.Receipt, error) {
	return n.SendGas(ctx, from, to, value, data, 3_000_000)
}

// SendGas is Send with another gas limit, for heavy calls such as creating a V3 pool.
func (n *Node) SendGas(ctx context.Context, from, to common.Address, value *big.Int, data []byte, gas uint64) (*types.Receipt, error) {
	return n.send(ctx, from, &to, value, data, gas)
}

// Create sends a contract-creation transaction (creation bytecode and constructor arguments)
// from any address, impersonated, and waits for it. Unlike Deploy, a revert is returned as a
// receipt to read, not an error.
func (n *Node) Create(ctx context.Context, from common.Address, value *big.Int, code []byte) (*types.Receipt, error) {
	return n.send(ctx, from, nil, value, code, 15_000_000)
}

func (n *Node) send(ctx context.Context, from common.Address, to *common.Address, value *big.Int, data []byte, gas uint64) (*types.Receipt, error) {
	if err := n.RPC.CallContext(ctx, nil, "anvil_impersonateAccount", from); err != nil {
		return nil, fmt.Errorf("impersonate %s: %w", from.Hex(), err)
	}
	tx := map[string]any{"from": from, "data": hexutil.Bytes(data), "gas": hexutil.Uint64(gas)}
	if to != nil {
		tx["to"] = *to
	}
	if value != nil {
		tx["value"] = (*hexutil.Big)(value)
	}
	var hash common.Hash
	if err := n.RPC.CallContext(ctx, &hash, "eth_sendTransaction", tx); err != nil {
		return nil, err
	}
	return n.WaitReceipt(ctx, hash)
}

// Deploy creates a contract from any address (impersonated) and returns its address.
func (n *Node) Deploy(ctx context.Context, from common.Address, code []byte) (common.Address, *types.Receipt, error) {
	if err := n.RPC.CallContext(ctx, nil, "anvil_impersonateAccount", from); err != nil {
		return common.Address{}, nil, fmt.Errorf("impersonate %s: %w", from.Hex(), err)
	}
	tx := map[string]any{"from": from, "data": hexutil.Bytes(code), "gas": hexutil.Uint64(15_000_000)}
	var hash common.Hash
	if err := n.RPC.CallContext(ctx, &hash, "eth_sendTransaction", tx); err != nil {
		return common.Address{}, nil, err
	}
	r, err := n.WaitReceipt(ctx, hash)
	if err != nil {
		return common.Address{}, nil, err
	}
	if r.Status != types.ReceiptStatusSuccessful {
		return common.Address{}, r, errors.New("deployment reverted")
	}
	return r.ContractAddress, r, nil
}

// WaitReceipt polls for a receipt. Anvil mines each transaction at once, so this is a few
// milliseconds; it never sleeps a second the way go-ethereum's bind.WaitMined does.
//
// Until Anvil has mined the transaction it asks the upstream RPC about the unknown hash, and some
// public RPCs answer that with an error rather than "not found", so errors are retried for a while.
func (n *Node) WaitReceipt(ctx context.Context, hash common.Hash) (*types.Receipt, error) {
	giveUp := time.Now().Add(15 * time.Second)
	for {
		r, err := n.Client.TransactionReceipt(ctx, hash)
		if err == nil {
			return r, nil
		}
		if !errors.Is(err, ethereum.NotFound) && time.Now().After(giveUp) {
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// SetBalance gives addr wei of the native coin.
func (n *Node) SetBalance(ctx context.Context, addr common.Address, wei *big.Int) error {
	return n.RPC.CallContext(ctx, nil, "anvil_setBalance", addr, (*hexutil.Big)(wei))
}

// SetStorage writes one storage slot of addr.
func (n *Node) SetStorage(ctx context.Context, addr common.Address, slot, value common.Hash) error {
	return n.RPC.CallContext(ctx, nil, "anvil_setStorageAt", addr, slot, value)
}

// Snapshot saves the chain state; Revert goes back to it (and uses it up, as Anvil does).
func (n *Node) Snapshot(ctx context.Context) (string, error) {
	var id string
	err := n.RPC.CallContext(ctx, &id, "evm_snapshot")
	return id, err
}

func (n *Node) Revert(ctx context.Context, id string) error {
	var ok bool
	if err := n.RPC.CallContext(ctx, &ok, "evm_revert", id); err != nil {
		return err
	}
	if !ok {
		return errors.New("anvil refused to revert")
	}
	return nil
}

// Warp moves the clock forward and mines blocks along the way, one per interval, so a rule that
// counts blocks since a buy sees them pass as well as one that counts seconds.
func (n *Node) Warp(ctx context.Context, seconds int64) error {
	blocks, interval := uint64(seconds), uint64(1)
	if seconds > 100 {
		interval = uint64((seconds + 99) / 100)
		blocks = (uint64(seconds) + interval - 1) / interval
	}
	return n.RPC.CallContext(ctx, nil, "anvil_mine", hexutil.Uint64(blocks), hexutil.Uint64(interval))
}

func freePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}

func tail(s string) string {
	if len(s) > 600 {
		return "..." + s[len(s)-600:]
	}
	return s
}
