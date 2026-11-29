package evm

import (
	"encoding/hex"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestPackCall(t *testing.T) {
	me := common.HexToAddress("0x00000000000000000000000000000000000000aa")
	data, err := PackCall("setFees(uint256,address,bool)", []string{"25", "me", "true"}, me)
	if err != nil {
		t.Fatal(err)
	}
	// selector of setFees(uint256,address,bool), then three words
	if len(data) != 4+3*32 {
		t.Fatalf("got %d bytes", len(data))
	}
	if got := hex.EncodeToString(data[4:36]); got != "0000000000000000000000000000000000000000000000000000000000000019" {
		t.Errorf("first word %s", got)
	}
	if common.BytesToAddress(data[36:68]) != me {
		t.Errorf("me was not the wallet")
	}
	if data[99] != 1 {
		t.Errorf("bool word %x", data[68:100])
	}
	for _, bad := range [][]string{{"x", "me", "true"}, {"-1", "me", "true"}, {"1", "0x12", "true"}, {"1", "me", "maybe"}, {"1"}} {
		if _, err := PackCall("setFees(uint256,address,bool)", bad, me); err == nil {
			t.Errorf("%v packed, want an error", bad)
		}
	}
	if _, err := PackCall("f(uint8)", []string{"256"}, me); err == nil {
		t.Errorf("256 fit a uint8")
	}
}

func TestUnits(t *testing.T) {
	cases := []struct {
		v    *big.Int
		dec  int
		want string
	}{
		{Ether(1), 18, "1"},
		{big.NewInt(1500000), 6, "1.5"},
		{big.NewInt(1), 18, "<0.000001"},
		{big.NewInt(0), 18, "0"},
		{nil, 18, "0"},
	}
	for _, c := range cases {
		if got := Units(c.v, c.dec); got != c.want {
			t.Errorf("Units(%v, %d) = %s, want %s", c.v, c.dec, got, c.want)
		}
	}
}

func TestTaxPct(t *testing.T) {
	if p := TaxPct(big.NewInt(1000), big.NewInt(900)); p == nil || *p != 10 {
		t.Errorf("1000 -> 900 = %v", p)
	}
	if p := TaxPct(big.NewInt(1000), big.NewInt(1100)); p == nil || *p != 0 {
		t.Errorf("more than expected should be 0, got %v", p)
	}
	if p := TaxPct(nil, big.NewInt(1)); p != nil {
		t.Errorf("no baseline should be nil")
	}
}

func TestRevertReason(t *testing.T) {
	msg := "Trading not enabled"
	out := append([]byte{}, errorSel...)
	packed, _ := strArgs.Pack(msg)
	out = append(out, packed...)
	if got := revertReason(frame{Output: out}); got != `"Trading not enabled"` {
		t.Errorf("Error(string) = %s", got)
	}
	panicOut := append(append([]byte{}, panicSel...), common.LeftPadBytes([]byte{0x11}, 32)...)
	if got := revertReason(frame{Output: panicOut}); got != "panic 0x11" {
		t.Errorf("Panic(0x11) = %s", got)
	}
	if got := revertReason(frame{Output: []byte{0xde, 0xad, 0xbe, 0xef}}); got != "custom error 0xdeadbeef" {
		t.Errorf("custom = %s", got)
	}
	if got := revertReason(frame{Error: "execution reverted"}); got != "" {
		t.Errorf("bare revert = %q", got)
	}
}

func TestParseUnits(t *testing.T) {
	for in, want := range map[string]string{"1000": "1000000000000000000000", "0.25": "250000000000000000", "1,000.5": "1000500000000000000000", "0": "0"} {
		got, err := ParseUnits(in, 18)
		if err != nil || got.String() != want {
			t.Errorf("%q: %v %v, want %s", in, got, err, want)
		}
	}
	if got, err := ParseUnits("12.345678", 6); err != nil || got.String() != "12345678" {
		t.Errorf("6 decimals: %v %v", got, err)
	}
	for _, bad := range []string{"", "-1", "abc", "1e18", "1/2", "0.0000001"} {
		if _, err := ParseUnits(bad, 6); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestParseWord(t *testing.T) {
	for in, want := range map[string]string{
		"5":   "0x0000000000000000000000000000000000000000000000000000000000000005",
		"0x5": "0x0000000000000000000000000000000000000000000000000000000000000005",
		"0x000000000000000000000000000000000000dEaD": "0x000000000000000000000000000000000000000000000000000000000000dead",
	} {
		got, err := ParseWord(in)
		if err != nil || got.Hex() != want {
			t.Errorf("%q: %s %v", in, got.Hex(), err)
		}
	}
	for _, bad := range []string{"-1", "0xzz", "0x" + strings.Repeat("ff", 33), "1.5"} {
		if _, err := ParseWord(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
	// balanceOf of 0x…Be11a in a mapping at slot 1, as Solidity lays it out
	holder := common.BytesToHash(common.HexToAddress("0x00000000000000000000000000000000000Be11a").Bytes())
	if got := MappingSlot(holder, common.BigToHash(big.NewInt(1))); got != crypto.Keccak256Hash(holder.Bytes(), common.LeftPadBytes([]byte{1}, 32)) {
		t.Errorf("mapping slot %s", got.Hex())
	}
}
