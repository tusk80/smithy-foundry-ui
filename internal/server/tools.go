package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"

	"github.com/tusk80/smithy-foundry-ui/internal/evm"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

// The fork tools: balances, storage, code, the clock, state files and the block list. Every tool
// that changes the fork answers with the change and the new state, as it joins the undo history.

type changeReply struct {
	Change *workspace.Change `json:"change"`
	State
}

// address reads a required 0x address; it answers 400 and returns false when it isn't one.
func address(w http.ResponseWriter, s, what string) (common.Address, bool) {
	s = strings.TrimSpace(s)
	if !common.IsHexAddress(s) {
		fail(w, http.StatusBadRequest, what+" must be a 0x address")
		return common.Address{}, false
	}
	return common.HexToAddress(s), true
}

// tool runs a fork tool with a time limit and answers with its change, or 422 with its error.
func (s *Server) tool(w http.ResponseWriter, r *http.Request, limit time.Duration, fn func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error)) {
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), limit)
		defer cancel()
		ch, err := fn(ctx, ws)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, changeReply{ch, stateOf(ws)}, rpc)
	})
}

func (s *Server) setBalance(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address string `json:"address"`
		Token   string `json:"token"` // "" for the native coin
		Amount  string `json:"amount"`
	}
	if !decode(w, r, &req) {
		return
	}
	holder, ok := address(w, req.Address, "the holder")
	if !ok {
		return
	}
	var token common.Address
	if strings.TrimSpace(req.Token) != "" {
		if token, ok = address(w, req.Token, "the token"); !ok {
			return
		}
	}
	s.tool(w, r, time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.SetBalance(ctx, holder, token, req.Amount)
	})
}

type slotRequest struct {
	Address string `json:"address"`
	Slot    string `json:"slot"`  // a whole number or 0x hex
	Key     string `json:"key"`   // optional: a mapping key; the slot is then keccak(key . slot)
	Value   string `json:"value"` // for a write: a whole number or 0x hex
}

// slot reads the request's contract and slot, working out a mapping entry's slot from its key.
func (req slotRequest) slot(w http.ResponseWriter) (common.Address, common.Hash, bool) {
	addr, ok := address(w, req.Address, "the contract")
	if !ok {
		return addr, common.Hash{}, false
	}
	slot, err := evm.ParseWord(req.Slot)
	if err != nil {
		fail(w, http.StatusBadRequest, "slot: "+err.Error())
		return addr, slot, false
	}
	if k := strings.TrimSpace(req.Key); k != "" {
		key, err := evm.ParseWord(k)
		if err != nil {
			fail(w, http.StatusBadRequest, "key: "+err.Error())
			return addr, slot, false
		}
		slot = evm.MappingSlot(key, slot)
	}
	return addr, slot, true
}

func (s *Server) readSlot(w http.ResponseWriter, r *http.Request) {
	var req slotRequest
	if !decode(w, r, &req) {
		return
	}
	addr, slot, ok := req.slot(w)
	if !ok {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		word, err := ws.ReadSlot(r.Context(), addr, slot)
		if err != nil {
			fail(w, http.StatusBadGateway, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, word, rpc)
	})
}

func (s *Server) writeSlot(w http.ResponseWriter, r *http.Request) {
	var req slotRequest
	if !decode(w, r, &req) {
		return
	}
	addr, slot, ok := req.slot(w)
	if !ok {
		return
	}
	value, err := evm.ParseWord(req.Value)
	if err != nil {
		fail(w, http.StatusBadRequest, "value: "+err.Error())
		return
	}
	s.tool(w, r, time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.WriteSlot(ctx, addr, slot, value)
	})
}

func (s *Server) setCode(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Address string `json:"address"`
		From    string `json:"from"` // copy the code of this address, or
		Code    string `json:"code"` // use this bytecode ("" or "0x" removes the code)
	}
	if !decode(w, r, &req) {
		return
	}
	addr, ok := address(w, req.Address, "the address")
	if !ok {
		return
	}
	var from common.Address
	var code []byte
	if strings.TrimSpace(req.From) != "" {
		if from, ok = address(w, req.From, "the address to copy from"); !ok {
			return
		}
	} else if c := strings.TrimSpace(req.Code); c != "" && c != "0x" {
		var err error
		if code, err = hexutil.Decode(c); err != nil {
			fail(w, http.StatusBadRequest, "the code must be 0x hex")
			return
		}
	}
	s.tool(w, r, time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.SetCode(ctx, addr, from, code)
	})
}

func (s *Server) mine(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Blocks   uint64 `json:"blocks"`
		Interval uint64 `json:"interval"` // seconds between blocks
	}
	if !decode(w, r, &req) {
		return
	}
	s.tool(w, r, 2*time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.Mine(ctx, req.Blocks, req.Interval)
	})
}

func (s *Server) setTime(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Time int64 `json:"time"` // unix seconds
	}
	if !decode(w, r, &req) {
		return
	}
	if req.Time <= 0 {
		fail(w, http.StatusBadRequest, "the time must be unix seconds")
		return
	}
	s.tool(w, r, time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.SetTime(ctx, time.Unix(req.Time, 0))
	})
}

// maxState caps an uploaded state file.
const maxState = 256 << 20

func (s *Server) dumpState(w http.ResponseWriter, r *http.Request) {
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		state, err := ws.DumpState(ctx)
		if err != nil {
			fail(w, http.StatusBadGateway, redact(err.Error(), rpc))
			return
		}
		if rpc != "" { // a state file holds chain data, never the RPC; make sure of it
			state = []byte(strings.ReplaceAll(string(state), rpc, "<rpc>"))
		}
		block := ws.Fork.Block
		if head, err := ws.Node().Client.BlockNumber(ctx); err == nil {
			block = head
		}
		name := fmt.Sprintf("smithy-%s-%d.json", ws.Fork.Chain.Key, block)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		w.Header().Set("Cache-Control", "no-store")
		w.Write(state)
	})
}

// loadState takes the state file as the request body; ?name= is its file name, for the history.
func (s *Server) loadState(w http.ResponseWriter, r *http.Request) {
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxState))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			fail(w, http.StatusRequestEntityTooLarge, "the state file is larger than 256 MB")
			return
		}
		fail(w, http.StatusBadRequest, "could not read the state file")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if name == "" || len(name) > 120 {
		name = "a state file"
	}
	s.tool(w, r, 2*time.Minute, func(ctx context.Context, ws *workspace.Workspace) (*workspace.Change, error) {
		return ws.LoadState(ctx, file, name)
	})
}

func (s *Server) blocks(w http.ResponseWriter, r *http.Request) {
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		b, err := ws.ListBlocks(ctx)
		if err != nil {
			fail(w, http.StatusBadGateway, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, b, rpc)
	})
}
