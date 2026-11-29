package dex

import (
	"context"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/ethereum/go-ethereum/rpc"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// liveTokens are long-lived tokens with deep pools, one per preset chain.
var liveTokens = map[string]common.Address{
	"bsc":  common.HexToAddress("0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82"), // CAKE
	"eth":  common.HexToAddress("0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984"), // UNI
	"base": common.HexToAddress("0xcbB7C0000aB88B473b1f5aFd9ef808440eed33Bf"), // cbBTC
	"arb":  common.HexToAddress("0x912CE59144191C1204E64559FE8253a0e49E6548"), // ARB
	"pol":  common.HexToAddress("0x53E0bca35eC356BD5ddDFebbD1Fc0fD03FaBad39"), // LINK
}

// TestMarketsLive finds a real token's pools on each chain and, for the deepest pool of every
// kind of route (V2 or V3, direct or through a stablecoin), simulates buy, approve and sell on the
// chain's own RPC with eth_simulateV1. Nothing is sent: the simulation runs on a copy of the
// latest block. It runs with SMITHY_LIVE=1.
func TestMarketsLive(t *testing.T) {
	if os.Getenv("SMITHY_LIVE") == "" {
		t.Skip("set SMITHY_LIVE=1 to find and simulate trades on the real chains")
	}
	for _, c := range chains.All {
		t.Run(c.Key, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()
			rc, err := rpc.DialContext(ctx, c.RPCs[0])
			if err != nil {
				t.Fatal(err)
			}
			n := &anvil.Node{RPC: rc, Client: ethclient.NewClient(rc)}
			defer n.Close()

			markets, err := Find(ctx, n, c, liveTokens[c.Key])
			if err != nil {
				t.Fatal(err)
			}
			seen := map[string]bool{}
			for i, m := range markets {
				t.Logf("%d. %-36s %s depth %s %s", i+1, m.Describe(), m.Pool.Address.Hex(), evm.Units(m.Depth, 18), c.Native)
				if i > 0 && m.Depth.Cmp(markets[i-1].Depth) > 0 {
					t.Errorf("markets are not deepest first")
				}
				kind := m.Pool.DEX.Kind + " via " + m.Via()
				if seen[kind] {
					continue
				}
				seen[kind] = true
				simulate(t, ctx, rc, n, m)
			}
			if !seen[chains.V3+" via "] && !seen[chains.V3+" via USDC"] && !seen[chains.V3+" via USDT"] {
				t.Errorf("no V3 pool found for the token")
			}
		})
	}
}

type simCall struct {
	From  common.Address `json:"from"`
	To    common.Address `json:"to"`
	Value *hexutil.Big   `json:"value,omitempty"`
	Data  hexutil.Bytes  `json:"data"`
	Gas   hexutil.Uint64 `json:"gas"`
}

type simResult struct {
	Status     hexutil.Uint64 `json:"status"`
	ReturnData hexutil.Bytes  `json:"returnData"`
	Logs       []struct {
		Address common.Address `json:"address"`
		Topics  []common.Hash  `json:"topics"`
		Data    hexutil.Bytes  `json:"data"`
	} `json:"logs"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// simulate buys with a little of the native coin, then sells half of what arrived, in one
// simulated block from a fresh wallet that the simulation gives coins to.
func simulate(t *testing.T, ctx context.Context, rc *rpc.Client, n *anvil.Node, m Market) {
	t.Helper()
	key, _ := crypto.GenerateKey()
	w := crypto.PubkeyToAddress(key.PublicKey)
	spend := evm.Pow10(16) // 0.01 BNB or ETH
	if m.Chain.Native == "POL" {
		spend = evm.Ether(20)
	}
	quote := m.Quote(ctx, n, spend, true)
	if quote == nil || quote.Sign() == 0 {
		t.Errorf("%s: no quote for a buy", m.Describe())
		return
	}
	buy, err := m.BuyTx(w, spend)
	if err != nil {
		t.Fatal(err)
	}
	// Sell half the quote: the buy pays at least about that, and the approve covers it.
	half := new(big.Int).Quo(quote, big.NewInt(2))
	approve, _ := m.ApproveTx(half)
	sell, err := m.SellTx(w, half)
	if err != nil {
		t.Fatal(err)
	}
	var calls []simCall
	for _, tx := range []Tx{buy, approve, sell} {
		calls = append(calls, simCall{From: w, To: tx.To, Value: (*hexutil.Big)(tx.Value), Data: tx.Data, Gas: 3_000_000})
	}
	var blocks []struct {
		Calls []simResult `json:"calls"`
	}
	req := map[string]any{
		"blockStateCalls": []any{map[string]any{
			"stateOverrides": map[string]any{w.Hex(): map[string]any{"balance": (*hexutil.Big)(evm.Ether(100))}},
			"calls":          calls,
		}},
		"traceTransfers": true,
	}
	if err := rc.CallContext(ctx, &blocks, "eth_simulateV1", req, "latest"); err != nil {
		t.Fatalf("eth_simulateV1: %v", err)
	}
	if len(blocks) != 1 || len(blocks[0].Calls) != 3 {
		t.Fatalf("eth_simulateV1 answered %d blocks", len(blocks))
	}
	got := new(big.Int)
	for _, l := range blocks[0].Calls[0].Logs {
		if l.Address == m.Token && len(l.Topics) == 3 && l.Topics[0] == evm.TransferTopic && common.BytesToAddress(l.Topics[2].Bytes()) == w {
			got.Add(got, new(big.Int).SetBytes(l.Data))
		}
	}
	// traceTransfers logs native coin moves as Transfers from this pseudo-address.
	eth := common.HexToAddress("0xEeeeeEeeeEeEeeEeEeEeeEEEeeeeEeeeeeeeEEeE")
	paid := new(big.Int)
	for _, l := range blocks[0].Calls[2].Logs {
		if l.Address == eth && len(l.Topics) == 3 && common.BytesToAddress(l.Topics[2].Bytes()) == w {
			paid.Add(paid, new(big.Int).SetBytes(l.Data))
		}
	}
	for i, step := range []string{"buy", "approve", "sell"} {
		r := blocks[0].Calls[i]
		if r.Status != 1 {
			msg := ""
			if r.Error != nil {
				msg = r.Error.Message
			}
			t.Errorf("%s on %s failed: %s %x", step, m.Describe(), msg, r.ReturnData)
			return
		}
	}
	// The buy should pay what the quote said, give or take rounding; these tokens take no tax.
	short := new(big.Int).Sub(quote, got)
	if got.Sign() == 0 || new(big.Int).Mul(short.Abs(short), big.NewInt(1000)).Cmp(quote) > 0 {
		t.Errorf("%s: the buy paid %s, the quote said %s", m.Describe(), got, quote)
	}
	if paid.Sign() == 0 {
		t.Errorf("%s: the sell paid the wallet no %s", m.Describe(), m.Chain.Native)
	}
	t.Logf("   simulated: %s %s -> %s tokens (quote %s), sold half for %s %s", evm.Units(spend, 18), m.Chain.Native,
		got, quote, evm.Units(paid, 18), strings.ToLower(m.Chain.Native))
}
