package steps

import (
	"math/big"
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	cases := []struct {
		line string
		want []string // each step's Text
	}{
		{"buy 0.1, sell 40%, sell 2%, wait 1d, sell all", []string{"buy 0.1", "sell 40%", "sell 2%", "wait 1d", "sell all"}},
		{"but 0.1 sell 40 sell 2", []string{"buy 0.1", "sell 40%", "sell 2%"}},
		{"buy 0.5bnb then sell 100%", []string{"buy 0.5", "sell all"}},
		{"buy 20 pol, buy 1matic", []string{"buy 20", "buy 1"}},
		{"sell 1000 tokens; transfer 10%", []string{"sell 1000 tokens", "transfer 10%"}},
		{"wait 90s\nwait 2 h\nwait 1w", []string{"wait 1m30s", "wait 2h", "wait 1w"}},
		{"as owner call setFees(uint256,address) 5 me", []string{"as owner call setFees(uint256,address) 5 me"}},
		{"as 0x000000000000000000000000000000000000dEaD call pause()", []string{"as 0x0000…dead call pause()"}},
		{"call pause() and undo and reset and status", []string{"as owner call pause()", "undo", "reset", "status"}},
	}
	for _, c := range cases {
		got, err := Parse(c.line)
		if err != nil {
			t.Errorf("%q: %v", c.line, err)
			continue
		}
		var texts []string
		for _, s := range got {
			texts = append(texts, s.Text)
		}
		if strings.Join(texts, "|") != strings.Join(c.want, "|") {
			t.Errorf("%q: got %q, want %q", c.line, texts, c.want)
		}
	}
}

func TestParseAmounts(t *testing.T) {
	st, err := Parse("buy 0.25")
	if err != nil || st[0].Native.Cmp(new(big.Int).Mul(big.NewInt(25), big.NewInt(1e16))) != 0 {
		t.Errorf("buy 0.25 = %v wei, %v", st[0].Native, err)
	}
	st, _ = Parse("sell 12.5%")
	if st[0].Percent.Cmp(big.NewRat(25, 2)) != 0 {
		t.Errorf("sell 12.5%% = %v", st[0].Percent)
	}
	st, _ = Parse("wait 1.5h")
	if st[0].Seconds != 5400 {
		t.Errorf("wait 1.5h = %ds", st[0].Seconds)
	}
}

func TestParseErrors(t *testing.T) {
	for _, line := range []string{
		"", "hello", "buy", "buy -1", "buy 5000", "sell 150%", "sell 5 apples",
		"wait 2y", "wait 0", "undo 3", "call pause", "as nobody call pause()", "call f(bytes32[]) 1",
	} {
		if _, err := Parse(line); err == nil {
			t.Errorf("%q parsed, want an error", line)
		}
	}
}
