package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGuard(t *testing.T) {
	h := (&Server{AnvilBin: "anvil"}).Handler()
	cases := []struct {
		name, method, host, origin, ctype string
		want                              int
	}{
		{"page", "GET", "127.0.0.1:8420", "", "", 200},
		{"localhost", "GET", "localhost:8420", "", "", 200},
		{"rebinding", "GET", "evil.example:8420", "", "", 403},
		{"other site", "POST", "127.0.0.1:8420", "https://evil.example", "application/json", 403},
		{"form post", "POST", "127.0.0.1:8420", "", "text/plain", 415},
		{"own page", "POST", "127.0.0.1:8420", "http://127.0.0.1:8420", "application/json", 400},
	}
	for _, c := range cases {
		path := "/api/chains"
		body := ""
		if c.method == "POST" {
			path, body = "/api/fork", "{"
		}
		r := httptest.NewRequest(c.method, path, strings.NewReader(body))
		r.Host = c.host
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if c.ctype != "" {
			r.Header.Set("Content-Type", c.ctype)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: %d, want %d", c.name, w.Code, c.want)
		}
	}
}

func TestNoFork(t *testing.T) {
	h := (&Server{AnvilBin: "anvil"}).Handler()
	for _, path := range []string{"/api/steps", "/api/undo", "/api/contract", "/api/contract/send", "/api/lab",
		"/api/tools/balance", "/api/tools/storage", "/api/tools/code", "/api/tools/state"} {
		body := `{"line":"buy 1","address":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","token":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","from":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","slot":"0","amount":"1"}`
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "127.0.0.1:8420"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusConflict {
			t.Errorf("%s without a fork: %d, want 409", path, w.Code)
		}
	}
}

func TestReplyRedacts(t *testing.T) {
	w := httptest.NewRecorder()
	rpc := "https://node.example/key?a=1&b=2"
	reply(w, 200, map[string]string{"error": "Post " + rpc + " failed", "key": "etherscan-secret-123"}, rpc, "etherscan-secret-123")
	if s := w.Body.String(); strings.Contains(s, "key?a") || strings.Contains(s, "secret") {
		t.Errorf("leaked: %s", s)
	}
}

func TestRedact(t *testing.T) {
	rpc := "https://bsc.example/v1/secret-key"
	got := redact(`Post "https://bsc.example/v1/secret-key": 429 and https://other.example/x?k=1`, rpc)
	if strings.Contains(got, "secret") || strings.Contains(got, "k=1") {
		t.Errorf("leaked: %s", got)
	}
}

func TestOpenValidates(t *testing.T) {
	h := (&Server{AnvilBin: "anvil"}).Handler()
	for _, body := range []string{
		`{"chain":"solana"}`,
		`{"chain":"bsc","address":"cake"}`,
		`{"chain":"bsc","rpc":"file:///etc/passwd"}`,
	} {
		r := httptest.NewRequest("POST", "/api/fork", strings.NewReader(body))
		r.Host = "127.0.0.1:8420"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s: %d, want 400", body, w.Code)
		}
	}
}

func TestToolsValidate(t *testing.T) {
	h := (&Server{AnvilBin: "anvil"}).Handler()
	for path, body := range map[string]string{
		"/api/tools/balance":       `{"address":"0x12"}`,
		"/api/tools/storage":       `{"address":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","slot":"-1"}`,
		"/api/tools/storage/write": `{"address":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","slot":"0","value":"0xzz"}`,
		"/api/tools/code":          `{"address":"0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82","code":"nothex"}`,
		"/api/tools/time":          `{"time":0}`,
	} {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.Host = "127.0.0.1:8420"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusBadRequest {
			t.Errorf("%s %s: %d, want 400 (%s)", path, body, w.Code, w.Body)
		}
	}
}
