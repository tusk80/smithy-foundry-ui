package server

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/forge"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

// The user's own code: build it with forge, then deploy a contract on the fork, open a contract
// already there with its ABI, or put its code at an address.

// builtContract is one contract of a build, as the page sees it.
type builtContract struct {
	ID   int             `json:"id"`
	Name string          `json:"name"`
	File string          `json:"file"`
	ABI  json.RawMessage `json:"abi"`
}

type buildReply struct {
	Root      string          `json:"root,omitempty"`
	Project   bool            `json:"project"` // Root is a Foundry project
	Contracts []builtContract `json:"contracts"`
	Skipped   []string        `json:"skipped,omitempty"`
}

// buildCode compiles the user's code and keeps its contracts for the calls below.
func (s *Server) buildCode(w http.ResponseWriter, r *http.Request) {
	var req forge.Request
	if !decode(w, r, &req) {
		return
	}
	s.mu.Lock()
	bin := s.ForgeBin
	s.mu.Unlock()
	if bin == "" {
		fail(w, http.StatusConflict, "Smithy needs Foundry's forge to build code; download it on this page")
		return
	}
	res, err := forge.Build(r.Context(), bin, req)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	s.buildMu.Lock()
	s.build = res.Contracts
	s.buildMu.Unlock()
	out := buildReply{Root: res.Root, Project: res.Project, Contracts: []builtContract{}, Skipped: res.Skipped}
	for i, c := range res.Contracts {
		out.Contracts = append(out.Contracts, builtContract{ID: i, Name: c.Name, File: c.File, ABI: c.ABI})
	}
	reply(w, http.StatusOK, out, "")
}

// built is a contract of the last build by its id, or nil after answering 409.
func (s *Server) built(w http.ResponseWriter, id int) *contract.Built {
	s.buildMu.Lock()
	defer s.buildMu.Unlock()
	if id < 0 || id >= len(s.build) {
		fail(w, http.StatusConflict, "build the code again: Smithy no longer has that contract")
		return nil
	}
	return s.build[id]
}

func (s *Server) deployBuilt(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ID    int               `json:"id"`
		Args  []json.RawMessage `json:"args"`
		From  string            `json:"from"`
		Value string            `json:"value"`
	}
	if !decode(w, r, &req) {
		return
	}
	c := s.built(w, req.ID)
	if c == nil {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		out, err := ws.Deploy(ctx, c, req.Args, req.From, req.Value)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		reply(w, http.StatusOK, sendReply{out, stateOf(ws)}, rpc)
	})
}

// target reads a build id and an address on the fork.
type target struct {
	ID      int    `json:"id"`
	Address string `json:"address"`
}

func (s *Server) target(w http.ResponseWriter, r *http.Request) (*contract.Built, common.Address, bool) {
	var req target
	if !decode(w, r, &req) {
		return nil, common.Address{}, false
	}
	addr, ok := address(w, req.Address, "the contract")
	if !ok {
		return nil, common.Address{}, false
	}
	c := s.built(w, req.ID)
	return c, addr, c != nil
}

// attachBuilt opens a contract already on the fork with a build's ABI, so an unverified contract
// whose source the user has gets its functions named.
func (s *Server) attachBuilt(w http.ResponseWriter, r *http.Request) {
	c, addr, ok := s.target(w, r)
	if !ok {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		ws.Book.Remember(addr, c)
		info, err := ws.Load(ctx, addr, contract.LoadOptions{})
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, info, rpc)
	})
}

// codeBuilt puts a build's code at an address, keeping that address's storage and balance, and
// remembers the build's ABI for it. Like the Code fork tool, it joins the undo history.
func (s *Server) codeBuilt(w http.ResponseWriter, r *http.Request) {
	c, addr, ok := s.target(w, r)
	if !ok {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		ch, err := ws.SetCode(ctx, addr, common.Address{}, c.Runtime)
		if err != nil {
			fail(w, http.StatusBadGateway, redact(strings.TrimSpace(err.Error()), rpc))
			return
		}
		ws.Book.Remember(addr, c)
		reply(w, http.StatusOK, changeReply{ch, stateOf(ws)}, rpc)
	})
}
