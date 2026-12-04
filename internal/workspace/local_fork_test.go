package workspace_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/forge"
)

// A contract built from the user's code deploys with its constructor's arguments, opens in the
// contract panel with the build's ABI, can replace a contract's code, and undoes like any call.
func TestLocalCode(t *testing.T) {
	ws, ctx := open(t)
	bin, err := exec.LookPath("forge")
	if err != nil {
		t.Skip("forge is not on PATH")
	}
	src := `// SPDX-License-Identifier: MIT
pragma solidity ^0.8.20;
contract Counter {
    uint256 public count;
    address public owner;
    event Started(uint256 at);
    constructor(uint256 start) payable { count = start; owner = msg.sender; emit Started(start); }
    function bump() external { count++; }
}
`
	res, err := forge.Build(ctx, bin, forge.Request{Name: "Counter.sol", Source: src})
	if err != nil {
		t.Fatal(err)
	}
	counter := res.Contracts[0]
	me := ws.Fork.Caller

	if _, err := ws.Deploy(ctx, counter, args("1", "2"), me, ""); err == nil {
		t.Error("a deploy with the wrong number of arguments was sent")
	}
	before := len(ws.History())
	r, err := ws.Deploy(ctx, counter, args("41"), me, "0.5")
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK || !common.IsHexAddress(r.To) || r.ToName != "Counter" || r.Label != "deploy Counter(41)" {
		t.Fatalf("deploy: %+v", r)
	}
	if len(r.Events) != 1 || r.Events[0].Name != "Started" {
		t.Errorf("the constructor's event should be decoded: %+v", r.Events)
	}
	addr := common.HexToAddress(r.To)
	info, err := ws.Load(ctx, addr, contract.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if info.Source != contract.FromSource || info.Name != "Counter" || !strings.EqualFold(info.Owner, me) || info.Balance != "0.5" {
		t.Errorf("loaded %s from %q, owner %s, balance %s", info.Name, info.Source, info.Owner, info.Balance)
	}
	if _, err := ws.Send(ctx, contract.Request{Address: r.To, Selector: fn(t, info, "bump").Selector, Args: args(), From: me}); err != nil {
		t.Fatal(err)
	}
	read, err := ws.Read(ctx, contract.Request{Address: r.To, Selector: fn(t, info, "count").Selector, Args: args(), From: me})
	if err != nil || !read.OK || read.Outputs[0].Value != "42" {
		t.Errorf("count after a bump: %+v %v", read, err)
	}

	// The build's code at another address keeps that address's storage: count reads its slot 0.
	other := common.HexToAddress("0x00000000000000000000000000000000000C0de2")
	if _, err := ws.SetCode(ctx, other, common.Address{}, counter.Runtime); err != nil {
		t.Fatal(err)
	}
	ws.Book.Remember(other, counter)
	if info, err := ws.Load(ctx, other, contract.LoadOptions{}); err != nil || info.Source != contract.FromSource {
		t.Errorf("the replaced code should open with the build's ABI: %+v %v", info, err)
	}

	for range 3 {
		if _, err := ws.Undo(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(ws.History()) != before {
		t.Errorf("history holds %d entries after the undos, want %d", len(ws.History()), before)
	}
	if code, _ := ws.Node().Client.CodeAt(ctx, addr, nil); len(code) != 0 {
		t.Error("undo left the deployed contract on the fork")
	}
}
