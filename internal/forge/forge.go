// Package forge builds the user's own Solidity with Foundry's forge, so Smithy can deploy it on
// the fork, read a live contract with its ABI, or put its code at an address. It builds a single
// .sol file, a folder of them, or a Foundry project, where imports and remappings work as usual.
// The build goes to a temporary folder: nothing is written into the user's project.
package forge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/contract"
)

// Request names the code to build: a path on this machine, or one file's source sent by the page.
type Request struct {
	Path   string `json:"path"`   // a .sol file, a folder of them, or a Foundry project
	Name   string `json:"name"`   // with Source: the file's name, such as "MyToken.sol"
	Source string `json:"source"` // one file's Solidity, for a file chosen in the browser
}

// Result is what a build made.
type Result struct {
	Root      string            // the project or folder that was built
	Project   bool              // Root is a Foundry project, with a foundry.toml
	Contracts []*contract.Built // deployable contracts, by file then name
	Skipped   []string          // contracts left out, with why
}

// Build compiles req with forge, which picks and downloads the right solc for each file.
func Build(ctx context.Context, forgeBin string, req Request) (*Result, error) {
	tmp, err := os.MkdirTemp("", "smithy-build-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	var root, only string // only: the one file whose contracts are wanted, relative to root
	project := false
	switch {
	case strings.TrimSpace(req.Source) != "":
		name := filepath.Base(strings.TrimSpace(req.Name))
		if !strings.HasSuffix(name, ".sol") || name == ".sol" {
			name = "Contract.sol"
		}
		root = filepath.Join(tmp, "src")
		if err := os.MkdirAll(root, 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(req.Source), 0o644); err != nil {
			return nil, err
		}
		only = name
	case strings.TrimSpace(req.Path) != "":
		p, err := filepath.Abs(strings.Trim(strings.TrimSpace(req.Path), `"'`))
		if err != nil {
			return nil, err
		}
		st, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("%s: no such file or folder on this computer", p)
		}
		dir := p
		if !st.IsDir() {
			if !strings.HasSuffix(p, ".sol") {
				return nil, fmt.Errorf("%s is not a .sol file", filepath.Base(p))
			}
			dir = filepath.Dir(p)
		}
		root = dir
		if r, ok := projectRoot(dir); ok {
			root, project = r, true
		}
		if !st.IsDir() {
			if only, err = filepath.Rel(root, p); err != nil {
				return nil, err
			}
		}
	default:
		return nil, errors.New("give a .sol file, a folder or a Foundry project")
	}

	out := filepath.Join(tmp, "out")
	args := []string{"build", "--root", root, "--out", out, "--cache-path", filepath.Join(tmp, "cache"), "--color", "never"}
	if !project {
		args = append(args, "--contracts", root)
	}
	if only != "" {
		args = append(args, filepath.Join(root, only))
	} else {
		args = append(args, "--skip", "test", "--skip", "script")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, forgeBin, args...)
	cmd.Env = append(os.Environ(), "NO_COLOR=1")
	anvil.Quiet(cmd)
	if logs, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("forge could not build it:\n%s", tidy(string(logs), tmp))
	}
	res, err := read(out, filepath.ToSlash(only), project)
	if err != nil {
		return nil, err
	}
	if req.Source == "" {
		res.Root, res.Project = root, project
	}
	return res, nil
}

// projectRoot is the nearest folder at or above dir with a foundry.toml.
func projectRoot(dir string) (string, bool) {
	for {
		if _, err := os.Stat(filepath.Join(dir, "foundry.toml")); err == nil {
			return dir, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", false
		}
		dir = up
	}
}

// artifact is the part of a forge artifact Smithy reads.
type artifact struct {
	ABI      json.RawMessage `json:"abi"`
	Bytecode struct {
		Object string `json:"object"`
	} `json:"bytecode"`
	Deployed struct {
		Object string `json:"object"`
	} `json:"deployedBytecode"`
	Metadata struct {
		Settings struct {
			Target map[string]string `json:"compilationTarget"`
		} `json:"settings"`
	} `json:"metadata"`
}

// read collects the deployable contracts of the build in out: those of the file only, or with
// no file given, every one except libraries' and the project's tests and scripts.
func read(out, only string, project bool) (*Result, error) {
	res := &Result{}
	err := filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "build-info" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".json") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var a artifact
		if json.Unmarshal(raw, &a) != nil || len(a.Metadata.Settings.Target) != 1 {
			return nil
		}
		var file, name string
		for f, n := range a.Metadata.Settings.Target {
			file, name = filepath.ToSlash(f), n
		}
		if !wanted(file, only, project) {
			return nil
		}
		code, cerr := hexutil.Decode(a.Bytecode.Object)
		runtime, rerr := hexutil.Decode(a.Deployed.Object)
		switch {
		case strings.Contains(a.Bytecode.Object, "__$"):
			res.Skipped = append(res.Skipped, name+": it uses an external library, which Smithy can't link yet")
		case cerr != nil || rerr != nil || len(code) == 0:
			// an interface or an abstract contract: nothing to deploy
		default:
			res.Contracts = append(res.Contracts, &contract.Built{Name: name, File: file, ABI: a.ABI, Bytecode: code, Runtime: runtime})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(res.Contracts, func(i, j int) bool {
		a, b := res.Contracts[i], res.Contracts[j]
		return a.File < b.File || a.File == b.File && a.Name < b.Name
	})
	if len(res.Contracts) == 0 {
		return res, errors.New("the build has no contract to deploy: only interfaces, abstract contracts or libraries")
	}
	return res, nil
}

func wanted(file, only string, project bool) bool {
	if only != "" {
		return file == only || strings.HasSuffix(file, "/"+only)
	}
	if strings.HasSuffix(file, ".t.sol") || strings.HasSuffix(file, ".s.sol") {
		return false
	}
	for _, skip := range []string{"lib/", "node_modules/", "test/", "script/"} {
		if strings.HasPrefix(file, skip) || (!project && strings.Contains(file, "/"+skip)) {
			return false
		}
	}
	return true
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// tidy keeps the useful end of forge's output, without colour codes or the temporary folder's path.
func tidy(s, tmp string) string {
	s = strings.ReplaceAll(ansi.ReplaceAllString(s, ""), tmp+string(filepath.Separator), "")
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > 40 {
		lines = append([]string{"…"}, lines[len(lines)-40:]...)
	}
	return strings.Join(lines, "\n")
}
