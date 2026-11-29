package contract

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

func TestMethodFromSig(t *testing.T) {
	m, err := methodFromSig("swap((address,uint24,bool)[],bytes32,uint8)")
	if err != nil {
		t.Fatal(err)
	}
	if m.Sig != "swap((address,uint24,bool)[],bytes32,uint8)" || len(m.Inputs) != 3 {
		t.Errorf("sig %s, %d inputs", m.Sig, len(m.Inputs))
	}
	if got := Selector("transfer(address,uint256)"); got != "0xa9059cbb" {
		t.Errorf("selector %s", got)
	}
	for _, bad := range []string{"noparens", "f(foo)", "f((uint256)", "(uint256)"} {
		if _, err := methodFromSig(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestSelectors(t *testing.T) {
	// DUP1 PUSH4 a9059cbb EQ PUSH2 0x0040 JUMPI, then PUSH4 70a08231 DUP2 EQ, then a PUSH32
	// whose data holds 63 aabbccdd 14 (which is data, not code), then PUSH4 without an EQ.
	code := common.FromHex("0x8063a9059cbb1461004057" + "6370a082318114" +
		"7f" + "63aabbccdd14" + strings.Repeat("00", 26) + "6311223344" + "50")
	got := Selectors(code)
	if strings.Join(got, ",") != "0xa9059cbb,0x70a08231" {
		t.Errorf("selectors %v", got)
	}
}

func TestPackAndDisplay(t *testing.T) {
	m, _ := methodFromSig("configure((address,uint24,bool),uint256[],bytes4,string)")
	me := common.HexToAddress("0x00000000000000000000000000000000000000aa")
	var args []json.RawMessage
	for _, s := range []string{`["me", 500, true]`, `["1", "0x10"]`, `"0x12345678"`, `"hi"`} {
		args = append(args, json.RawMessage(s))
	}
	data, err := Pack(m, args, me)
	if err != nil {
		t.Fatal(err)
	}
	vals, err := Values(m.Inputs, data[4:])
	if err != nil {
		t.Fatal(err)
	}
	tuple := vals[0].Value.([]Value)
	if tuple[0].Value != me.Hex() || tuple[1].Value != "500" || tuple[2].Value != true {
		t.Errorf("tuple %+v", tuple)
	}
	if arr := vals[1].Value.([]Value); arr[1].Value != "16" {
		t.Errorf("array %+v", arr)
	}
	if vals[2].Value != "0x12345678" || vals[3].Value != "hi" {
		t.Errorf("bytes4 %v string %v", vals[2].Value, vals[3].Value)
	}
	bad := map[string][]string{
		"too few":     {`["me", 1, true]`},
		"not address": {`["bob", 1, true]`, `[]`, `"0x00"`, `""`},
		"overflow":    {`["me", 16777216, true]`, `[]`, `"0x00"`, `""`},
		"bytes4 long": {`["me", 1, true]`, `[]`, `"0x1234567890"`, `""`},
	}
	for name, raw := range bad {
		var a []json.RawMessage
		for _, s := range raw {
			a = append(a, json.RawMessage(s))
		}
		if _, err := Pack(m, a, me); err == nil {
			t.Errorf("%s packed", name)
		}
	}
}

func TestSigDB(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if !strings.HasPrefix(r.URL.Path, "/signature-database/v1/lookup") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(`{"ok":true,"result":{"function":{"0x6570f956":[{"name":"evil()","filtered":true},{"name":"TradingNotOpen()","filtered":false}],"0xdeadbeef":null},"event":{}}}`))
	}))
	defer srv.Close()
	d := &SigDB{HTTP: srv.Client(), SourcifyURL: srv.URL}
	got := d.Funcs(context.Background(), []string{"0x6570f956", "0xdeadbeef", "0xa9059cbb"})
	if got["0x6570f956"] != "TradingNotOpen()" || got["0xa9059cbb"] != "transfer(address,uint256)" {
		t.Errorf("lookup %v", got)
	}
	if _, ok := got["0xdeadbeef"]; ok {
		t.Errorf("unknown selector named")
	}
	d.Funcs(context.Background(), []string{"0x6570f956", "0xdeadbeef"})
	if calls != 1 {
		t.Errorf("answers should be cached, misses too: %d calls", calls)
	}
}

func TestSigDBFallsBackTo4byte(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/signatures") {
			w.Write([]byte(`{"results":[{"id":9,"text_signature":"collision()"},{"id":3,"text_signature":"setFee(uint256)"}]}`))
			return
		}
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	d := &SigDB{HTTP: srv.Client(), SourcifyURL: srv.URL, FourByteURL: srv.URL}
	if got := d.Funcs(context.Background(), []string{"0x69fe0e2d"}); got["0x69fe0e2d"] != "setFee(uint256)" {
		t.Errorf("fallback %v", got)
	}
}

const vaultABI = `[{"type":"function","name":"owner","inputs":[],"outputs":[{"name":"","type":"address"}],"stateMutability":"view"}]`

func TestSources(t *testing.T) {
	addr := common.HexToAddress("0x0000000000000000000000000000000000000abc")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/v2/contract/56/"+addr.Hex()):
			w.Write([]byte(`{"abi":` + vaultABI + `,"compilation":{"name":"Vault"},"match":"exact_match"}`))
		case strings.HasPrefix(r.URL.Path, "/v2/contract/"):
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"customCode":"not_found"}`))
		case r.URL.Query().Get("apikey") == "good" && r.URL.Query().Get("address") == addr.Hex():
			abiString, _ := json.Marshal(vaultABI)
			w.Write([]byte(`{"status":"1","message":"OK","result":[{"ABI":` + string(abiString) + `,"ContractName":"Vault"}]}`))
		case r.URL.Query().Get("apikey") == "good":
			w.Write([]byte(`{"status":"1","message":"OK","result":[{"ABI":"Contract source code not verified","ContractName":""}]}`))
		default:
			w.Write([]byte(`{"status":"0","message":"NOTOK","result":"Invalid API Key (#err2)"}`))
		}
	}))
	defer srv.Close()
	s := &Sources{HTTP: srv.Client(), SourcifyURL: srv.URL, EtherscanURL: srv.URL}
	ctx := context.Background()

	if v, err := s.sourcify(ctx, 56, addr); err != nil || v.Name != "Vault" || len(v.ABI.Methods) != 1 {
		t.Errorf("sourcify: %+v %v", v, err)
	}
	if _, err := s.sourcify(ctx, 56, common.Address{}); err != errNotVerified {
		t.Errorf("sourcify miss: %v", err)
	}
	if v, err := s.etherscan(ctx, 56, addr, "good"); err != nil || v.Name != "Vault" {
		t.Errorf("etherscan: %+v %v", v, err)
	}
	if _, err := s.etherscan(ctx, 56, common.Address{}, "good"); err != errNotVerified {
		t.Errorf("etherscan miss: %v", err)
	}
	if _, err := s.etherscan(ctx, 56, addr, "secret-bad-key"); err == nil || strings.Contains(err.Error(), "secret") || !strings.Contains(err.Error(), "Invalid API Key") {
		t.Errorf("etherscan bad key: %v", err)
	}
}

func TestPasted(t *testing.T) {
	asString, _ := json.Marshal(vaultABI)
	for name, text := range map[string]string{
		"array":    vaultABI,
		"artifact": `{"abi":` + vaultABI + `,"bytecode":{"object":"0x"}}`,
		"string":   string(asString),
	} {
		v, err := Pasted(text)
		if err != nil || len(v.ABI.Methods) != 1 {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := Pasted(`{"bytecode":"0x"}`); err == nil {
		t.Errorf("an artifact without an ABI was accepted")
	}
}

func TestRevertReason(t *testing.T) {
	b := &Book{Sigs: &SigDB{Offline: true}}
	out := common.FromHex("0x4e487b710000000000000000000000000000000000000000000000000000000000000011")
	if got := b.revertReason(context.Background(), out); got != "panic 0x11 (arithmetic overflow or underflow)" {
		t.Errorf("panic: %s", got)
	}
	// ERC20InsufficientBalance(address,uint256,uint256) is built in
	data := append(common.FromHex(Selector("ERC20InsufficientBalance(address,uint256,uint256)")), make([]byte, 96)...)
	data[4+95] = 7
	if got := b.revertReason(context.Background(), data); !strings.HasPrefix(got, "ERC20InsufficientBalance(0x0000000000000000000000000000000000000000, 0, 7)") {
		t.Errorf("custom: %s", got)
	}
	if got := b.revertReason(context.Background(), common.FromHex("0xdeadbeef")); got != "custom error 0xdeadbeef" {
		t.Errorf("unknown: %s", got)
	}
}

func TestCommonViews(t *testing.T) {
	for sig := range commonViews {
		m, err := methodFromSig(sig)
		if err != nil || m.StateMutability != "view" || len(m.Outputs) == 0 {
			t.Errorf("%s: %v %q %d outputs", sig, err, m.StateMutability, len(m.Outputs))
		}
	}
	if m, _ := methodFromSig("transfer(address,uint256)"); m.StateMutability != "nonpayable" || len(m.Outputs) != 0 {
		t.Errorf("transfer should stay a write with no known outputs, got %q", m.StateMutability)
	}
	if f := function(mustSig(t, "balanceOf(address)"), true, false); f.Mutability != "view" {
		t.Errorf("guessed balanceOf: %q", f.Mutability)
	}
	if f := function(mustSig(t, "burn(uint256)"), true, false); f.Mutability != "unknown" {
		t.Errorf("guessed burn: %q", f.Mutability)
	}
}

func mustSig(t *testing.T, sig string) abi.Method {
	t.Helper()
	m, err := methodFromSig(sig)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCommonNames(t *testing.T) {
	for sig, names := range commonNames {
		_, inputs, err := splitSig(sig)
		if err != nil || len(inputs) != len(names) {
			t.Fatalf("%s: %v, %d inputs for %d names", sig, err, len(inputs), len(names))
		}
	}
	ev, err := eventFromSig("Transfer(address,address,uint256)", 2)
	if err != nil || ev.Inputs[0].Name != "from" || ev.Inputs[2].Name != "value" {
		t.Fatalf("Transfer: %v %+v", err, ev.Inputs)
	}
}
