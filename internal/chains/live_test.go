package chains

import (
	"context"
	"math/big"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

var presetABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[
	 {"name":"factory","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]},
	 {"name":"WETH","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]},
	 {"name":"WETH9","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"address"}]},
	 {"name":"feeAmountTickSpacing","type":"function","stateMutability":"view","inputs":[{"type":"uint24"}],"outputs":[{"type":"int24"}]},
	 {"name":"decimals","type":"function","stateMutability":"view","inputs":[],"outputs":[{"type":"uint8"}]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

// TestPresetsLive checks every preset against its real chain, read only: the chain ID, that the
// routers and quoters belong to the factories listed with them and use the wrapped coin, that the
// V3 fee tiers are enabled, and the stablecoins' decimals. It runs with SMITHY_LIVE=1 and the
// first public RPC of each chain.
func TestPresetsLive(t *testing.T) {
	if os.Getenv("SMITHY_LIVE") == "" {
		t.Skip("set SMITHY_LIVE=1 to check the presets against the real chains")
	}
	for _, c := range All {
		t.Run(c.Key, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			client, err := ethclient.DialContext(ctx, c.RPCs[0])
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			if id, err := client.ChainID(ctx); err != nil || id.Int64() != c.ID {
				t.Fatalf("chain id %v %v, want %d", id, err, c.ID)
			}
			call := func(to common.Address, method string, args ...any) any {
				t.Helper()
				data, err := presetABI.Pack(method, args...)
				if err != nil {
					t.Fatal(err)
				}
				out, err := client.CallContract(ctx, ethereum.CallMsg{To: &to, Data: data}, nil)
				if err != nil {
					t.Errorf("%s.%s: %v", to.Hex(), method, err)
					return nil
				}
				v, err := presetABI.Unpack(method, out)
				if err != nil || len(v) != 1 {
					t.Errorf("%s.%s: %v", to.Hex(), method, err)
					return nil
				}
				return v[0]
			}
			if d := call(c.Wrapped, "decimals"); d != uint8(18) {
				t.Errorf("W%s decimals %v", c.Native, d)
			}
			for _, s := range c.Stables {
				if d := call(s.Address, "decimals"); d != uint8(s.Decimals) {
					t.Errorf("%s decimals %v, preset says %d", s.Symbol, d, s.Decimals)
				}
			}
			for _, d := range c.DEXes {
				if f := call(d.Router, "factory"); f != d.Factory {
					t.Errorf("%s router's factory is %v, preset says %s", d.Name, f, d.Factory.Hex())
				}
				if d.Kind == V2 {
					if w := call(d.Router, "WETH"); w != c.Wrapped {
						t.Errorf("%s router's WETH is %v", d.Name, w)
					}
					continue
				}
				for _, a := range []common.Address{d.Router, d.Quoter} {
					if w := call(a, "WETH9"); w != c.Wrapped {
						t.Errorf("%s %s WETH9 is %v", d.Name, a.Hex(), w)
					}
				}
				if f := call(d.Quoter, "factory"); f != d.Factory {
					t.Errorf("%s quoter's factory is %v", d.Name, f)
				}
				for _, fee := range d.Fees {
					if s, ok := call(d.Factory, "feeAmountTickSpacing", big.NewInt(int64(fee))).(*big.Int); !ok || s.Sign() <= 0 {
						t.Errorf("%s fee tier %d is not enabled", d.Name, fee)
					}
				}
			}
		})
	}
}
