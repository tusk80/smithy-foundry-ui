// Package forktest has the helpers fork tests share: start a BSC fork, build and deploy the
// fixture contracts in testdata/fixtures, and give a token a PancakeSwap pool. Tests that use it
// skip unless anvil and forge are installed and SMITHY_FORK_RPC names a BNB Smart Chain RPC.
package forktest

import (
	"context"
	"encoding/json"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Deployer is Anvil's first test account; it is impersonated, so no key is involved.
var Deployer = common.HexToAddress("0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266")

var (
	build    sync.Once
	buildErr string
)

// Dir is testdata/fixtures, built once per test binary.
func Dir(t *testing.T) string {
	t.Helper()
	_, file, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(file), "..", "..", "testdata", "fixtures")
	build.Do(func() {
		if out, err := exec.Command("forge", "build", "--root", dir).CombinedOutput(); err != nil {
			buildErr = string(out)
		}
	})
	if buildErr != "" {
		t.Fatalf("forge build: %s", buildErr)
	}
	return dir
}

// Artifact is a compiled fixture's ABI JSON and creation bytecode.
func Artifact(t *testing.T, name string) (abiJSON string, code []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(Dir(t), "out", name+".sol", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var art struct {
		ABI      json.RawMessage `json:"abi"`
		Bytecode struct {
			Object string `json:"object"`
		} `json:"bytecode"`
	}
	if err := json.Unmarshal(raw, &art); err != nil {
		t.Fatal(err)
	}
	code, err = hexutil.Decode(art.Bytecode.Object)
	if err != nil {
		t.Fatal(err)
	}
	return string(art.ABI), code
}

// Fork starts Anvil on a BSC fork, or skips the test.
func Fork(t *testing.T) (*anvil.Node, chains.Chain, string) {
	t.Helper()
	rpc := os.Getenv("SMITHY_FORK_RPC")
	if rpc == "" {
		t.Skip("set SMITHY_FORK_RPC to a BNB Smart Chain RPC to run fork tests")
	}
	for _, bin := range []string{"anvil", "forge"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s is not on PATH", bin)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	node, err := anvil.Spawn(ctx, "anvil", rpc, 0)
	if err != nil {
		t.Fatalf("start anvil: %s", strings.ReplaceAll(err.Error(), rpc, "<rpc>"))
	}
	t.Cleanup(node.Close)
	c, _ := chains.ByKey("bsc")
	if id, err := node.Client.ChainID(ctx); err != nil || id.Int64() != c.ID {
		t.Fatalf("SMITHY_FORK_RPC must serve BNB Smart Chain (56), got %v %v", id, err)
	}
	return node, c, rpc
}

// Deploy creates a fixture contract from Deployer with ABI-encoded constructor arguments.
func Deploy(t *testing.T, ctx context.Context, node *anvil.Node, name string, args ...[]byte) common.Address {
	t.Helper()
	if err := node.SetBalance(ctx, Deployer, evm.Ether(1000)); err != nil {
		t.Fatal(err)
	}
	_, code := Artifact(t, name)
	for _, a := range args {
		code = append(code, a...)
	}
	addr, _, err := node.Deploy(ctx, Deployer, code)
	if err != nil {
		t.Fatalf("deploy %s: %v", name, err)
	}
	return addr
}

var routerABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[{"name":"addLiquidityETH","type":"function","stateMutability":"payable",
	"inputs":[{"type":"address"},{"type":"uint256"},{"type":"uint256"},{"type":"uint256"},{"type":"address"},{"type":"uint256"}],
	"outputs":[{"type":"uint256"},{"type":"uint256"},{"type":"uint256"}]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

// Launch deploys a fixture token and adds 10 BNB and half its supply as liquidity on the chain's
// V2 exchange (PancakeSwap V2 on BSC).
func Launch(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, name string) common.Address {
	t.Helper()
	v2, ok := c.FirstDEX(chains.V2)
	if !ok {
		t.Fatalf("%s has no V2 exchange", c.Name)
	}
	token := Deploy(t, ctx, node, name, common.LeftPadBytes(v2.Factory.Bytes(), 32), common.LeftPadBytes(c.Wrapped.Bytes(), 32))
	half := new(big.Int).Mul(big.NewInt(500_000_000), evm.Ether(1))
	approve, _ := evm.ABI.Pack("approve", v2.Router, half)
	if r, err := node.Send(ctx, Deployer, token, nil, approve); err != nil || r.Status != 1 {
		t.Fatalf("approve: %v", err)
	}
	add, _ := routerABI.Pack("addLiquidityETH", token, half, new(big.Int), new(big.Int), Deployer, big.NewInt(time.Now().Add(time.Hour).Unix()))
	if r, err := node.Send(ctx, Deployer, v2.Router, evm.Ether(10), add); err != nil || r.Status != 1 {
		t.Fatalf("add liquidity: %v", err)
	}
	return token
}
