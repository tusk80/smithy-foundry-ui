// Package forktest has the helpers fork tests share: start a BSC fork, build and deploy the
// fixture contracts in testdata/fixtures, and give a token PancakeSwap V2 and V3 pools. Tests
// that use it skip unless anvil and forge are installed and SMITHY_FORK_RPC names a BNB Smart
// Chain RPC.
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

var fixtureABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[
	{"name":"addLiquidityETH","type":"function","stateMutability":"payable",
	 "inputs":[{"type":"address"},{"type":"uint256"},{"type":"uint256"},{"type":"uint256"},{"type":"address"},{"type":"uint256"}],
	 "outputs":[{"type":"uint256"},{"type":"uint256"},{"type":"uint256"}]},
	{"name":"addLiquidity","type":"function","stateMutability":"nonpayable",
	 "inputs":[{"type":"address"},{"type":"address"},{"type":"uint256"},{"type":"uint256"},{"type":"uint256"},{"type":"uint256"},{"type":"address"},{"type":"uint256"}],
	 "outputs":[{"type":"uint256"},{"type":"uint256"},{"type":"uint256"}]},
	{"name":"swapExactETHForTokens","type":"function","stateMutability":"payable",
	 "inputs":[{"type":"uint256"},{"type":"address[]"},{"type":"address"},{"type":"uint256"}],"outputs":[{"type":"uint256[]"}]},
	{"name":"createAndInitializePoolIfNecessary","type":"function","stateMutability":"payable",
	 "inputs":[{"type":"address"},{"type":"address"},{"type":"uint24"},{"type":"uint160"}],"outputs":[{"type":"address"}]},
	{"name":"mint","type":"function","stateMutability":"payable","inputs":[{"type":"tuple","components":[
	 {"name":"token0","type":"address"},{"name":"token1","type":"address"},{"name":"fee","type":"uint24"},
	 {"name":"tickLower","type":"int24"},{"name":"tickUpper","type":"int24"},
	 {"name":"amount0Desired","type":"uint256"},{"name":"amount1Desired","type":"uint256"},
	 {"name":"amount0Min","type":"uint256"},{"name":"amount1Min","type":"uint256"},
	 {"name":"recipient","type":"address"},{"name":"deadline","type":"uint256"}]}],
	 "outputs":[{"type":"uint256"},{"type":"uint128"},{"type":"uint256"},{"type":"uint256"}]},
	{"name":"deposit","type":"function","stateMutability":"payable","inputs":[],"outputs":[]},
	{"name":"setPair","type":"function","stateMutability":"nonpayable","inputs":[{"type":"address"}],"outputs":[]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

// PositionManager is PancakeSwap V3's NonfungiblePositionManager on BNB Smart Chain.
var PositionManager = common.HexToAddress("0x46A15B0b27311cedF172AB29E4f4766fbE7F4364")

// tickSpacing is PancakeSwap V3's tick spacing per fee tier.
var tickSpacing = map[uint32]int64{100: 1, 500: 10, 2500: 50, 10000: 200}

func later() *big.Int { return big.NewInt(time.Now().Add(time.Hour).Unix()) }

// send runs a call from Deployer and fails the test unless it goes through.
func send(t *testing.T, ctx context.Context, node *anvil.Node, to common.Address, value *big.Int, what string, data []byte, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	r, err := node.SendGas(ctx, Deployer, to, value, data, 15_000_000)
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
	if r.Status != 1 {
		t.Fatalf("%s reverted %s", what, evm.WhyReverted(ctx, node, r, func(a common.Address) string { return a.Hex() }, common.Address{}))
	}
}

func approve(t *testing.T, ctx context.Context, node *anvil.Node, token, spender common.Address, amount *big.Int) {
	t.Helper()
	data, err := evm.ABI.Pack("approve", spender, amount)
	send(t, ctx, node, token, nil, "approve", data, err)
}

func exchange(t *testing.T, c chains.Chain, kind string) chains.DEX {
	t.Helper()
	d, ok := c.FirstDEX(kind)
	if !ok {
		t.Fatalf("%s has no %s exchange", c.Name, kind)
	}
	return d
}

// Tokens is n whole fixture tokens (18 decimals).
func Tokens(n int64) *big.Int { return evm.Ether(n) }

// deploy creates a fixture token whose constructor makes its V2 pair against pairedWith.
func deploy(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, name string, pairedWith common.Address) common.Address {
	t.Helper()
	v2 := exchange(t, c, chains.V2)
	return Deploy(t, ctx, node, name, common.LeftPadBytes(v2.Factory.Bytes(), 32), common.LeftPadBytes(pairedWith.Bytes(), 32))
}

// Launch deploys a fixture token and adds 10 BNB and half its supply as liquidity on the chain's
// V2 exchange (PancakeSwap V2 on BSC).
func Launch(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, name string) common.Address {
	t.Helper()
	token := deploy(t, ctx, node, c, name, c.Wrapped)
	AddV2(t, ctx, node, c, token, 10)
	return token
}

// AddV2 adds bnb BNB and 50 million tokens per BNB to the token's V2 pair.
func AddV2(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, token common.Address, bnb int64) {
	t.Helper()
	v2 := exchange(t, c, chains.V2)
	tokens := Tokens(50_000_000 * bnb)
	approve(t, ctx, node, token, v2.Router, tokens)
	add, err := fixtureABI.Pack("addLiquidityETH", token, tokens, new(big.Int), new(big.Int), Deployer, later())
	send(t, ctx, node, v2.Router, evm.Ether(bnb), "add V2 liquidity", add, err)
}

// LaunchAgainst deploys a fixture token whose only pool is a V2 pair against coin, a stablecoin:
// Deployer buys coin with spend BNB and adds all of it with half the supply.
func LaunchAgainst(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, name string, coin common.Address, spend *big.Int) common.Address {
	t.Helper()
	v2 := exchange(t, c, chains.V2)
	if err := node.SetBalance(ctx, Deployer, evm.Ether(1000)); err != nil {
		t.Fatal(err)
	}
	buy, err := fixtureABI.Pack("swapExactETHForTokens", new(big.Int), []common.Address{c.Wrapped, coin}, Deployer, later())
	send(t, ctx, node, v2.Router, spend, "buy the stablecoin", buy, err)
	got, err := evm.CallBig(ctx, node, coin, "balanceOf", Deployer)
	if err != nil || got.Sign() == 0 {
		t.Fatalf("the deployer holds no stablecoin: %v", err)
	}
	token := deploy(t, ctx, node, c, name, coin)
	half := Tokens(500_000_000)
	approve(t, ctx, node, token, v2.Router, half)
	approve(t, ctx, node, coin, v2.Router, got)
	add, err := fixtureABI.Pack("addLiquidity", token, coin, half, got, new(big.Int), new(big.Int), Deployer, later())
	send(t, ctx, node, v2.Router, nil, "add V2 liquidity", add, err)
	return token
}

// LaunchV3 deploys a fixture token whose only liquidity is a PancakeSwap V3 pool at fee, holding
// bnb BNB and 50 million tokens per BNB over the full price range. The token's trade checks point
// at that pool, so a tax fixture taxes V3 trades.
func LaunchV3(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, name string, bnb int64, fee uint32) (token, pool common.Address) {
	t.Helper()
	token = deploy(t, ctx, node, c, name, c.Wrapped)
	pool = AddV3(t, ctx, node, c, token, bnb, fee)
	set, err := fixtureABI.Pack("setPair", pool)
	send(t, ctx, node, token, nil, "point the token at its V3 pool", set, err)
	return token, pool
}

// AddV3 adds bnb BNB and 50 million tokens per BNB as full-range liquidity to the token's
// PancakeSwap V3 pool at fee, creating the pool at that price if needed.
func AddV3(t *testing.T, ctx context.Context, node *anvil.Node, c chains.Chain, token common.Address, bnb int64, fee uint32) common.Address {
	t.Helper()
	if c.Key != "bsc" {
		t.Fatal("AddV3 needs BNB Smart Chain's PancakeSwap V3")
	}
	v3 := exchange(t, c, chains.V3)
	if err := node.SetBalance(ctx, Deployer, evm.Ether(1000)); err != nil {
		t.Fatal(err)
	}
	wrapped, tokens := evm.Ether(bnb), Tokens(50_000_000*bnb)
	t0, t1, a0, a1 := token, c.Wrapped, tokens, wrapped
	if new(big.Int).SetBytes(c.Wrapped.Bytes()).Cmp(new(big.Int).SetBytes(token.Bytes())) < 0 {
		t0, t1, a0, a1 = c.Wrapped, token, wrapped, tokens
	}
	// sqrtPriceX96 = sqrt(amount1 / amount0) * 2^96
	price := new(big.Int).Sqrt(new(big.Int).Quo(new(big.Int).Lsh(a1, 192), a0))
	fee24 := new(big.Int).SetUint64(uint64(fee))
	create, err := fixtureABI.Pack("createAndInitializePoolIfNecessary", t0, t1, fee24, price)
	send(t, ctx, node, PositionManager, nil, "create the V3 pool", create, err)
	pool, err := evm.CallAddr(ctx, node, v3.Factory, "getPool", t0, t1, fee24)
	if err != nil || pool == (common.Address{}) {
		t.Fatalf("the V3 pool was not created: %v", err)
	}
	deposit, err := fixtureABI.Pack("deposit")
	send(t, ctx, node, c.Wrapped, wrapped, "wrap BNB", deposit, err)
	approve(t, ctx, node, c.Wrapped, PositionManager, wrapped)
	approve(t, ctx, node, token, PositionManager, tokens)
	edge := 887272 / tickSpacing[fee] * tickSpacing[fee]
	mint, err := fixtureABI.Pack("mint", struct {
		Token0, Token1                 common.Address
		Fee, TickLower, TickUpper      *big.Int
		Amount0Desired, Amount1Desired *big.Int
		Amount0Min, Amount1Min         *big.Int
		Recipient                      common.Address
		Deadline                       *big.Int
	}{t0, t1, fee24, big.NewInt(-edge), big.NewInt(edge), a0, a1, new(big.Int), new(big.Int), Deployer, later()})
	send(t, ctx, node, PositionManager, nil, "add V3 liquidity", mint, err)
	return pool
}
