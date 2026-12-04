// Package foundry gets Foundry's anvil and forge for people who don't have Foundry installed: the
// official release for this machine, downloaded from Foundry's GitHub releases and checked against
// the SHA-256 published with it. Only anvil and forge are kept, in Smithy's own cache folder.
package foundry

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Version is the Foundry release Smithy downloads.
const Version = "v1.10.1"

// BaseURL is where Foundry's releases are downloaded from; tests point it elsewhere.
var BaseURL = "https://github.com/foundry-rs/foundry/releases/download"

// Release names the files of one platform's Foundry release.
type Release struct {
	Archive  string // foundry_v1.10.1_win32_amd64.zip
	Checksum string // foundry_v1.10.1_win32_amd64.sha256
	Exe      string // ".exe" on Windows
}

// Tools are the programs Smithy keeps from a release: anvil runs the fork, forge builds the
// user's own code.
var Tools = []string{"anvil", "forge"}

// For is the release for an operating system and architecture, as Go names them.
func For(goos, goarch string) (Release, bool) {
	platform, ext, exe := goos, "tar.gz", ""
	switch goos {
	case "linux", "darwin":
	case "windows":
		platform, ext, exe = "win32", "zip", ".exe"
		if goarch != "amd64" {
			return Release{}, false
		}
	default:
		return Release{}, false
	}
	if goarch != "amd64" && goarch != "arm64" {
		return Release{}, false
	}
	base := fmt.Sprintf("foundry_%s_%s_%s", Version, platform, goarch)
	return Release{Archive: base + "." + ext, Checksum: base + ".sha256", Exe: exe}, true
}

// Here is the release for this machine.
func Here() (Release, bool) { return For(runtime.GOOS, runtime.GOARCH) }

// Dir is where Smithy keeps the anvil it downloaded, inside the user's cache folder.
func Dir() (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cache, "smithy", "foundry-"+Version), nil
}

// Installed is the path of a tool ("anvil", "forge") Smithy downloaded before, if there is one.
func Installed(tool string) (string, bool) {
	r, ok := Here()
	dir, err := Dir()
	if !ok || err != nil {
		return "", false
	}
	p := filepath.Join(dir, tool+r.Exe)
	if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
		return p, true
	}
	return "", false
}

// Limits on what is downloaded and unpacked; a Foundry release is about 130 MB, anvil about 55.
const (
	maxArchive = 1 << 30
	maxBinary  = 512 << 20
)

// Install downloads this machine's Foundry release, checks its SHA-256 against the one Foundry
// publishes, and unpacks only the Tools into Dir, returning their paths by name. progress, if not
// nil, hears how much of the archive has arrived; total is 0 while unknown.
func Install(ctx context.Context, progress func(done, total int64)) (map[string]string, error) {
	r, ok := Here()
	if !ok {
		return nil, fmt.Errorf("Foundry has no release for %s/%s; install it from https://getfoundry.sh", runtime.GOOS, runtime.GOARCH)
	}
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	want, err := checksum(ctx, r)
	if err != nil {
		return nil, err
	}
	archive, err := os.CreateTemp(dir, "download-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	got, err := download(ctx, BaseURL+"/"+Version+"/"+r.Archive, archive, progress)
	if err != nil {
		return nil, err
	}
	if got != want {
		return nil, fmt.Errorf("%s did not match Foundry's published SHA-256, so it was not used", r.Archive)
	}
	paths := map[string]string{}
	for _, tool := range Tools {
		dest := filepath.Join(dir, tool+r.Exe)
		if err := unpack(archive, r, tool+r.Exe, dest); err != nil {
			return nil, err
		}
		paths[tool] = dest
	}
	return paths, nil
}

// checksum reads the SHA-256 Foundry publishes next to an archive: "<hex>  <name>" or "<hex> *<name>".
func checksum(ctx context.Context, r Release) (string, error) {
	var b strings.Builder
	if _, err := download(ctx, BaseURL+"/"+Version+"/"+r.Checksum, &limited{w: &b, n: 4096}, nil); err != nil {
		return "", err
	}
	fields := strings.Fields(b.String())
	if len(fields) == 0 || len(fields[0]) != 64 {
		return "", fmt.Errorf("%s does not hold a SHA-256", r.Checksum)
	}
	if _, err := hex.DecodeString(fields[0]); err != nil {
		return "", fmt.Errorf("%s does not hold a SHA-256", r.Checksum)
	}
	return strings.ToLower(fields[0]), nil
}

// download copies url into w and returns the SHA-256 of what it copied.
func download(ctx context.Context, url string, w io.Writer, progress func(done, total int64)) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("download %s: %w", path.Base(url), err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", path.Base(url), res.Status)
	}
	total := max(res.ContentLength, 0)
	if total > maxArchive {
		return "", fmt.Errorf("download %s: %d bytes is more than a Foundry release should be", path.Base(url), total)
	}
	h := sha256.New()
	var done int64
	buf := make([]byte, 256<<10)
	for {
		n, err := res.Body.Read(buf)
		if n > 0 {
			if done += int64(n); done > maxArchive {
				return "", fmt.Errorf("download %s: larger than a Foundry release should be", path.Base(url))
			}
			h.Write(buf[:n])
			if _, err := w.Write(buf[:n]); err != nil {
				return "", err
			}
			if progress != nil {
				progress(done, total)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", fmt.Errorf("download %s: %w", path.Base(url), err)
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// unpack copies the archive's file named bin to dest, through a temporary file so a half-written
// tool is never left where Smithy looks for one.
func unpack(f *os.File, r Release, bin, dest string) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	var src io.Reader
	if strings.HasSuffix(r.Archive, ".zip") {
		st, err := f.Stat()
		if err != nil {
			return err
		}
		zr, err := zip.NewReader(f, st.Size())
		if err != nil {
			return fmt.Errorf("open %s: %w", r.Archive, err)
		}
		for _, e := range zr.File {
			if path.Base(e.Name) == bin && !e.FileInfo().IsDir() {
				rc, err := e.Open()
				if err != nil {
					return err
				}
				defer rc.Close()
				src = rc
				break
			}
		}
	} else {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return fmt.Errorf("open %s: %w", r.Archive, err)
		}
		tr := tar.NewReader(gz)
		for {
			h, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return fmt.Errorf("read %s: %w", r.Archive, err)
			}
			if path.Base(h.Name) == bin && h.Typeflag == tar.TypeReg {
				src = tr
				break
			}
		}
	}
	if src == nil {
		return fmt.Errorf("%s has no %s in it", r.Archive, bin)
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), bin+".*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	n, err := io.Copy(tmp, io.LimitReader(src, maxBinary+1))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if n > maxBinary {
		return errors.New(bin + " in the archive is larger than it should be")
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dest)
}

// limited writes at most n bytes, for small files such as checksums.
type limited struct {
	w io.Writer
	n int
}

func (l *limited) Write(p []byte) (int, error) {
	if len(p) > l.n {
		return 0, errors.New("the checksum file is larger than it should be")
	}
	l.n -= len(p)
	return l.w.Write(p)
}
