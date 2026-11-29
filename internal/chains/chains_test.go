package chains

import (
	"strings"
	"testing"
)

func TestByKey(t *testing.T) {
	for key, want := range map[string]string{
		"bsc": "bsc", "56": "bsc", "ethereum": "eth", " Base ": "base",
		"arbitrum": "arb", "42161": "arb", "polygon": "pol", "matic": "pol", "137": "pol",
	} {
		c, err := ByKey(key)
		if err != nil || c.Key != want {
			t.Errorf("%q: %q %v, want %q", key, c.Key, err, want)
		}
	}
	if _, err := ByKey("solana"); err == nil || !strings.Contains(err.Error(), "bsc, eth, base, arb or pol") {
		t.Errorf("an unknown chain should list the keys: %v", err)
	}
}

// Every chain needs a V2 exchange (the fork test fixtures launch on it) and a V3 exchange with a
// quoter and fee tiers, and its stablecoins must not repeat the wrapped coin.
func TestPresetsComplete(t *testing.T) {
	for _, c := range All {
		v2, ok2 := c.FirstDEX(V2)
		v3, ok3 := c.FirstDEX(V3)
		if !ok2 || !ok3 || v2.Router == v3.Router {
			t.Errorf("%s: needs a V2 and a V3 exchange", c.Key)
		}
		if (v3.Quoter == [20]byte{}) || len(v3.Fees) == 0 {
			t.Errorf("%s: %s has no quoter or fee tiers", c.Key, v3.Name)
		}
		if len(c.RPCs) == 0 || c.Explorer == "" {
			t.Errorf("%s: no public RPC or explorer", c.Key)
		}
		for _, s := range c.Stables {
			if s.Address == c.Wrapped || s.Decimals == 0 {
				t.Errorf("%s: stablecoin %s", c.Key, s.Symbol)
			}
		}
	}
}
