package dex

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

var (
	bsc, _  = chains.ByKey("bsc")
	v2, _   = bsc.FirstDEX(chains.V2)
	v3, _   = bsc.FirstDEX(chains.V3)
	usdt    = bsc.Stables[0]
	tok     = common.HexToAddress("0x000000000000000000000000000000000000700c")
	wallet  = common.HexToAddress("0x00000000000000000000000000000000000Be11a")
	direct  = Market{Chain: bsc, Token: tok, Pool: Pool{DEX: v3, Address: common.HexToAddress("0x01"), Fee: 2500, Pair: bsc.WrappedCoin()}}
	bridged = Market{Chain: bsc, Token: tok, Pool: Pool{DEX: v3, Address: common.HexToAddress("0x02"), Fee: 10000, Pair: usdt},
		Bridge: &Pool{DEX: v3, Address: common.HexToAddress("0x03"), Fee: 100, Pair: usdt}}
)

func TestPath(t *testing.T) {
	tokens, fees := bridged.route(true)
	got := hex.EncodeToString(Path(tokens, fees))
	want := hex.EncodeToString(bsc.Wrapped.Bytes()) + "000064" + hex.EncodeToString(usdt.Address.Bytes()) + "002710" + hex.EncodeToString(tok.Bytes())
	if got != want {
		t.Errorf("buy path\n got %s\nwant %s", got, want)
	}
	tokens, fees = bridged.route(false)
	if tokens[0] != tok || tokens[2] != bsc.Wrapped || fees[0] != 10000 || fees[1] != 100 {
		t.Errorf("a sell should run the route backwards: %v %v", tokens, fees)
	}
	if tokens, fees := direct.route(true); len(tokens) != 2 || len(fees) != 1 {
		t.Errorf("a token paired with the wrapped coin is one hop: %v %v", tokens, fees)
	}
}

func TestFeeText(t *testing.T) {
	for fee, want := range map[uint32]string{0: "", 100: "0.01%", 500: "0.05%", 2500: "0.25%", 3000: "0.3%", 10000: "1%"} {
		if got := (Pool{Fee: fee}).FeeText(); got != want {
			t.Errorf("fee %d: %q, want %q", fee, got, want)
		}
	}
	if got := bridged.Describe(); got != "PancakeSwap V3 1%, paired with USDT" {
		t.Errorf("describe: %q", got)
	}
}

func TestV3Calldata(t *testing.T) {
	buy, err := bridged.BuyTx(wallet, evm.Ether(1))
	if err != nil {
		t.Fatal(err)
	}
	if buy.To != v3.Router || buy.Value.Cmp(evm.Ether(1)) != 0 || !bytes.Equal(buy.Data[:4], evm.ABI.Methods["exactInput"].ID) {
		t.Fatalf("buy: to %s value %s selector %x", buy.To.Hex(), buy.Value, buy.Data[:4])
	}
	args, err := evm.ABI.Methods["exactInput"].Inputs.Unpack(buy.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	p := args[0].(struct {
		Path             []byte         `json:"path"`
		Recipient        common.Address `json:"recipient"`
		AmountIn         *big.Int       `json:"amountIn"`
		AmountOutMinimum *big.Int       `json:"amountOutMinimum"`
	})
	if p.Recipient != wallet || p.AmountIn.Cmp(evm.Ether(1)) != 0 || len(p.Path) != 20*3+3*2 {
		t.Errorf("buy params %+v", p)
	}

	sell, err := bridged.SellTx(wallet, big.NewInt(42))
	if err != nil {
		t.Fatal(err)
	}
	if sell.Value != nil || !bytes.Equal(sell.Data[:4], evm.ABI.Methods["multicall"].ID) {
		t.Fatalf("sell: value %v selector %x", sell.Value, sell.Data[:4])
	}
	calls, err := evm.ABI.Methods["multicall"].Inputs.Unpack(sell.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	inner := calls[0].([][]byte)
	if len(inner) != 2 || !bytes.Equal(inner[0][:4], evm.ABI.Methods["exactInput"].ID) || !bytes.Equal(inner[1][:4], evm.ABI.Methods["unwrapWETH9"].ID) {
		t.Fatalf("a V3 sell is a swap to the router, then an unwrap to the wallet")
	}
	unwrap, _ := evm.ABI.Methods["unwrapWETH9"].Inputs.Unpack(inner[1][4:])
	if unwrap[1].(common.Address) != wallet {
		t.Errorf("unwrap pays %v", unwrap[1])
	}
}

func TestV2Calldata(t *testing.T) {
	m := Market{Chain: bsc, Token: tok, Pool: Pool{DEX: v2, Pair: usdt}, Bridge: &Pool{DEX: v2, Pair: usdt}}
	sell, err := m.SellTx(wallet, big.NewInt(42))
	if err != nil {
		t.Fatal(err)
	}
	method := evm.ABI.Methods["swapExactTokensForETHSupportingFeeOnTransferTokens"]
	args, err := method.Inputs.Unpack(sell.Data[4:])
	if err != nil {
		t.Fatal(err)
	}
	path := args[2].([]common.Address)
	if sell.To != v2.Router || len(path) != 3 || path[0] != tok || path[1] != usdt.Address || path[2] != bsc.Wrapped {
		t.Errorf("a V2 sell through USDT: to %s path %v", sell.To.Hex(), path)
	}
}

func TestNames(t *testing.T) {
	for a, want := range map[common.Address]string{
		bridged.Pool.Address:     "the pool",
		bridged.Bridge.Address:   "the WBNB/USDT pool",
		v3.Router:                "the router",
		usdt.Address:             "USDT",
		bsc.Wrapped:              "WBNB",
		common.HexToAddress("1"): "",
	} {
		if got := bridged.Name(a); got != want {
			t.Errorf("%s: %q, want %q", a.Hex(), got, want)
		}
	}
}
