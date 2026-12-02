package foundry

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFor(t *testing.T) {
	cases := map[[2]string]string{
		{"windows", "amd64"}: "foundry_" + Version + "_win32_amd64.zip",
		{"darwin", "arm64"}:  "foundry_" + Version + "_darwin_arm64.tar.gz",
		{"linux", "amd64"}:   "foundry_" + Version + "_linux_amd64.tar.gz",
	}
	for k, want := range cases {
		r, ok := For(k[0], k[1])
		if !ok || r.Archive != want || r.Checksum != strings.TrimSuffix(strings.TrimSuffix(want, ".zip"), ".tar.gz")+".sha256" {
			t.Errorf("%v: %+v %v", k, r, ok)
		}
	}
	if r, _ := For("windows", "amd64"); r.Binary != "anvil.exe" {
		t.Errorf("windows binary %q", r.Binary)
	}
	for _, k := range [][2]string{{"windows", "arm64"}, {"freebsd", "amd64"}, {"linux", "386"}} {
		if _, ok := For(k[0], k[1]); ok {
			t.Errorf("%v has no Foundry release", k)
		}
	}
}

// archive builds this machine's Foundry archive with a fake anvil among other tools.
func archive(t *testing.T, r Release, anvil []byte) []byte {
	t.Helper()
	files := map[string][]byte{"forge": []byte("forge"), r.Binary: anvil, "cast": []byte("cast")}
	var b bytes.Buffer
	if strings.HasSuffix(r.Archive, ".zip") {
		zw := zip.NewWriter(&b)
		for name, data := range files {
			w, _ := zw.Create(name)
			w.Write(data)
		}
		zw.Close()
		return b.Bytes()
	}
	gz := gzip.NewWriter(&b)
	tw := tar.NewWriter(gz)
	for name, data := range files {
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg})
		tw.Write(data)
	}
	tw.Close()
	gz.Close()
	return b.Bytes()
}

// serve stands in for Foundry's releases and points BaseURL at it; sum overrides the checksum.
func serve(t *testing.T, r Release, body []byte, sum string) {
	t.Helper()
	if sum == "" {
		h := sha256.Sum256(body)
		sum = hex.EncodeToString(h[:])
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/" + Version + "/" + r.Archive:
			w.Write(body)
		case "/" + Version + "/" + r.Checksum:
			w.Write([]byte(sum + " *" + r.Archive + "\n"))
		default:
			http.NotFound(w, req)
		}
	}))
	t.Cleanup(srv.Close)
	old := BaseURL
	BaseURL = srv.URL
	t.Cleanup(func() { BaseURL = old })
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("HOME", cache)
	t.Setenv("LocalAppData", cache)
}

func TestInstall(t *testing.T) {
	r, ok := Here()
	if !ok {
		t.Skip("Foundry has no release for " + runtime.GOOS + "/" + runtime.GOARCH)
	}
	body := archive(t, r, []byte("the anvil"))
	serve(t, r, body, "")
	if _, ok := Installed(); ok {
		t.Fatal("an anvil was installed before Install")
	}
	var last int64
	p, err := Install(context.Background(), func(done, total int64) { last = done })
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(p); string(got) != "the anvil" {
		t.Errorf("unpacked %q", got)
	}
	if last != int64(len(body)) {
		t.Errorf("progress ended at %d of %d", last, len(body))
	}
	if q, ok := Installed(); !ok || q != p {
		t.Errorf("Installed = %q %v, want %q", q, ok, p)
	}
	entries, _ := os.ReadDir(filepath.Dir(p))
	if len(entries) != 1 {
		t.Errorf("the folder should hold anvil alone, holds %d files", len(entries))
	}
}

func TestInstallRefusesABadChecksum(t *testing.T) {
	r, ok := Here()
	if !ok {
		t.Skip("Foundry has no release for " + runtime.GOOS + "/" + runtime.GOARCH)
	}
	serve(t, r, archive(t, r, []byte("the anvil")), strings.Repeat("0", 64))
	if _, err := Install(context.Background(), nil); err == nil || !strings.Contains(err.Error(), "SHA-256") {
		t.Fatalf("a download that does not match its checksum was used: %v", err)
	}
	if _, ok := Installed(); ok {
		t.Error("anvil was unpacked from an archive with the wrong checksum")
	}
}
