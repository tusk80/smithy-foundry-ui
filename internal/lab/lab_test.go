package lab

import (
	"strings"
	"testing"

	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/dex"
)

func TestSellNote(t *testing.T) {
	bsc, _ := chains.ByKey("bsc")
	v2, _ := bsc.FirstDEX(chains.V2)
	v3, _ := bsc.FirstDEX(chains.V3)
	onV3 := &Session{markets: []dex.Market{{Pool: dex.Pool{DEX: v3}}}}
	both := &Session{markets: []dex.Market{{Pool: dex.Pool{DEX: v3}}, {Pool: dex.Pool{DEX: v2}}}}

	if n := onV3.sellNote(`in the router: "PancakeLibrary: INSUFFICIENT_INPUT_AMOUNT"`); !strings.Contains(n, "received none") {
		t.Errorf("V2 router refusing: %q", n)
	}
	if n := onV3.sellNote(`in the pool: "IIA"`); !strings.Contains(n, "V3 pools never accept") || strings.Contains(n, "V2") {
		t.Errorf("V3 pool refusing, no V2 pool to suggest: %q", n)
	}
	if n := both.sellNote(`in the pool: "IIA"`); !strings.Contains(n, "PancakeSwap V2 pool") {
		t.Errorf("V3 pool refusing should point at the V2 pool: %q", n)
	}
	if n := both.sellNote(`in the token: "Transfers to the pool are paused"`); n != "" {
		t.Errorf("a token's own revert needs no note: %q", n)
	}
}
