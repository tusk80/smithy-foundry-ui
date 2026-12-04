package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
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

// The page's Quit button stops Smithy, and only when Smithy offers it.
func TestQuit(t *testing.T) {
	quit := make(chan struct{})
	for _, s := range []*Server{{AnvilBin: "anvil"}, {AnvilBin: "anvil", Quit: func() { close(quit) }}} {
		r := httptest.NewRequest("POST", "/api/quit", strings.NewReader("{}"))
		r.Host = "127.0.0.1:8420"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		want := http.StatusNotFound
		if s.Quit != nil {
			want = http.StatusNoContent
		}
		if w.Code != want {
			t.Errorf("quit with Quit set %v: %d, want %d", s.Quit != nil, w.Code, want)
		}
	}
	select {
	case <-quit:
	case <-time.After(time.Second):
		t.Error("Quit was not called")
	}
}

// Without anvil, forking waits for the page's download, which then makes Smithy ready.
func TestSetup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake anvil is a shell script")
	}
	fake := filepath.Join(t.TempDir(), "anvil")
	s := &Server{Install: func(ctx context.Context, progress func(done, total int64)) (map[string]string, error) {
		progress(5, 10)
		progress(10, 10)
		err := os.WriteFile(fake, []byte("#!/bin/sh\necho 'anvil Version: 1.7.1-stable'\n"), 0o755)
		return map[string]string{"anvil": fake, "forge": fake + "-forge"}, err
	}}
	h := s.Handler()
	do := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = "127.0.0.1:8420"
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := do("POST", "/api/fork", `{"chain":"bsc"}`); w.Code != http.StatusConflict {
		t.Errorf("forking without anvil: %d, want 409", w.Code)
	}
	if w := do("GET", "/api/setup", ""); !strings.Contains(w.Body.String(), `"needed":true`) {
		t.Errorf("setup before the download: %s", w.Body)
	}
	do("POST", "/api/setup", "{}")
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if body := do("GET", "/api/setup", "").Body.String(); strings.Contains(body, `"needed":false`) {
			if !strings.Contains(body, `"done":10`) {
				t.Errorf("progress after the download: %s", body)
			}
			if s.AnvilBin != fake {
				t.Errorf("AnvilBin = %q, want the downloaded %q", s.AnvilBin, fake)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("the download never finished: %s", do("GET", "/api/setup", "").Body)
}
