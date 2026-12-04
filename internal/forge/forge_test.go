package forge

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func forgeBin(t *testing.T) string {
	t.Helper()
	p, err := exec.LookPath("forge")
	if err != nil {
		t.Skip("forge is not on PATH")
	}
	return p
}

const counter = `// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;

interface ICounter { function count() external view returns (uint256); }

contract Counter is ICounter {
    uint256 public count;
    address public owner;
    constructor(uint256 start) payable { count = start; owner = msg.sender; }
    function bump() external { count++; }
}
`

func names(r *Result) []string {
	var out []string
	for _, c := range r.Contracts {
		out = append(out, c.File+":"+c.Name)
	}
	return out
}

func TestBuildASourceFromThePage(t *testing.T) {
	r, err := Build(context.Background(), forgeBin(t), Request{Name: "Counter.sol", Source: counter})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); len(got) != 1 || !strings.HasSuffix(got[0], "Counter.sol:Counter") {
		t.Fatalf("contracts %v: the interface should be left out", got)
	}
	c := r.Contracts[0]
	if len(c.Bytecode) == 0 || len(c.Runtime) == 0 || !strings.Contains(string(c.ABI), `"constructor"`) {
		t.Errorf("Counter is missing its code or ABI")
	}
}

func TestBuildAFileInAProject(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	file := filepath.Join(filepath.Dir(here), "..", "..", "testdata", "fixtures", "src", "Vault.sol")
	r, err := Build(context.Background(), forgeBin(t), Request{Path: file})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); len(got) != 1 || got[0] != "src/Vault.sol:Vault" {
		t.Errorf("contracts %v, want Vault alone", got)
	}
	if !strings.HasSuffix(r.Root, "fixtures") {
		t.Errorf("root %s should be the project with foundry.toml", r.Root)
	}
}

func TestBuildAProject(t *testing.T) {
	_, here, _, _ := runtime.Caller(0)
	dir := filepath.Join(filepath.Dir(here), "..", "..", "testdata", "fixtures")
	r, err := Build(context.Background(), forgeBin(t), Request{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(names(r), " ")
	for _, want := range []string{"src/Vault.sol:Vault", "src/TaxToken.sol:TaxToken", "src/FixtureProxy.sol:FixtureProxy"} {
		if !strings.Contains(got, want) {
			t.Errorf("%s missing from %s", want, got)
		}
	}
	if strings.Contains(got, ":FixtureToken") {
		t.Errorf("the abstract FixtureToken should be left out: %s", got)
	}
}

func TestBuildAFolderWithoutAProject(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Counter.sol"), []byte(counter), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := Build(context.Background(), forgeBin(t), Request{Path: dir})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); len(got) != 1 || !strings.HasSuffix(got[0], ":Counter") {
		t.Errorf("contracts %v", got)
	}
}

func TestBuildErrorsSayWhy(t *testing.T) {
	_, err := Build(context.Background(), forgeBin(t), Request{Name: "Broken.sol", Source: "pragma solidity ^0.8.20;\ncontract Broken { function f( }\n"})
	if err == nil || !strings.Contains(err.Error(), "Broken.sol") {
		t.Fatalf("a broken file should fail with forge's message: %v", err)
	}
	if strings.Contains(err.Error(), "smithy-build-") {
		t.Errorf("the message shows the temporary folder: %v", err)
	}
	if _, err := Build(context.Background(), forgeBin(t), Request{Path: "/no/such/file.sol"}); err == nil {
		t.Error("a missing path built")
	}
}
