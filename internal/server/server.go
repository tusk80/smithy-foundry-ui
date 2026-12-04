// Package server is the local HTTP API the web app talks to, and serves the app itself.
package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/foundry"
	"github.com/tusk80/smithy-foundry-ui/internal/lab"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

// Server keeps at most one fork open at a time.
type Server struct {
	AnvilBin string // empty until anvil is found or downloaded; the page then offers the download
	ForgeBin string // empty until forge is found or downloaded; needed only to build the user's code
	// Install downloads the Foundry tools, returning their paths by name; nil means foundry.Install.
	Install func(ctx context.Context, progress func(done, total int64)) (map[string]string, error)
	Quit    func()         // stops Smithy, from the page's Quit button; nil leaves it out
	Book    *contract.Book // shared across forks: names and signatures stay cached

	mu  sync.Mutex // guards ws and rpc; held while a fork starts or stops
	ws  *workspace.Workspace
	rpc string // the open fork's RPC URL, kept only to redact it; never sent to the page

	setup setup

	buildMu sync.Mutex
	build   []*contract.Built // the last build's contracts, by the ids the page was given
}

// setup is how getting anvil is going.
type setup struct {
	mu          sync.Mutex
	status      string // "", "downloading", "failed"
	done, total int64
	err         string
	cancel      context.CancelFunc
}

// State is what the page shows: the fork, the trade lab's token, and the undo history.
type State struct {
	Fork    workspace.Fork    `json:"fork"`
	Lab     *lab.Info         `json:"lab"`
	History []workspace.Entry `json:"history"`
}

// Handler is the whole app: the API under /api and the web app everywhere else.
func (s *Server) Handler() http.Handler {
	if s.Book == nil {
		s.Book = contract.NewBook()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/chains", s.chains)
	mux.HandleFunc("GET /api/state", s.state)
	mux.HandleFunc("GET /api/setup", s.setupState)
	mux.HandleFunc("POST /api/setup", s.startSetup)
	mux.HandleFunc("POST /api/fork", s.openFork)
	mux.HandleFunc("DELETE /api/fork", s.closeFork)
	mux.HandleFunc("POST /api/lab", s.openLab)
	mux.HandleFunc("POST /api/steps", s.steps)
	mux.HandleFunc("POST /api/undo", s.undo)
	mux.HandleFunc("POST /api/reset", s.reset)
	mux.HandleFunc("POST /api/quit", s.quit)
	mux.HandleFunc("POST /api/contract", s.load)
	mux.HandleFunc("POST /api/contract/read", s.read)
	mux.HandleFunc("POST /api/contract/send", s.send)
	mux.HandleFunc("POST /api/local/build", s.buildCode)
	mux.HandleFunc("POST /api/local/deploy", s.deployBuilt)
	mux.HandleFunc("POST /api/local/attach", s.attachBuilt)
	mux.HandleFunc("POST /api/local/code", s.codeBuilt)
	mux.HandleFunc("POST /api/tools/balance", s.setBalance)
	mux.HandleFunc("POST /api/tools/storage", s.readSlot)
	mux.HandleFunc("POST /api/tools/storage/write", s.writeSlot)
	mux.HandleFunc("POST /api/tools/code", s.setCode)
	mux.HandleFunc("POST /api/tools/mine", s.mine)
	mux.HandleFunc("POST /api/tools/time", s.setTime)
	mux.HandleFunc("GET /api/tools/state", s.dumpState)
	mux.HandleFunc("POST /api/tools/state", s.loadState)
	mux.HandleFunc("GET /api/tools/blocks", s.blocks)
	mux.Handle("/", app())
	return guard(mux)
}

// Close kills the open fork, if any.
func (s *Server) Close() {
	s.setup.mu.Lock()
	if s.setup.cancel != nil {
		s.setup.cancel()
	}
	s.setup.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ws != nil {
		s.ws.Close()
		s.ws = nil
	}
}

func (s *Server) current() (*workspace.Workspace, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ws, s.rpc
}

func stateOf(ws *workspace.Workspace) State {
	st := State{Fork: ws.Fork, History: ws.History()}
	if l := ws.Lab(); l != nil {
		info := l.Info
		st.Lab = &info
	}
	return st
}

func (s *Server) chains(w http.ResponseWriter, r *http.Request) {
	type chain struct {
		chains.Chain
		RPC string `json:"rpc"` // the public RPC used when the user gives none
	}
	out := make([]chain, 0, len(chains.All))
	for _, c := range chains.All {
		out = append(out, chain{c, c.RPCs[0]})
	}
	reply(w, http.StatusOK, out, "")
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	ws, rpc := s.current()
	if ws == nil {
		reply(w, http.StatusOK, nil, "") // no fork: the page shows the open form
		return
	}
	reply(w, http.StatusOK, stateOf(ws), rpc)
}

type forkRequest struct {
	Chain   string `json:"chain"`
	RPC     string `json:"rpc"`     // optional: the user's own RPC URL
	Block   uint64 `json:"block"`   // optional: fork at this block (needs an archive RPC)
	Address string `json:"address"` // optional: a token for the lab, or any contract
}

type forkReply struct {
	State
	Opened string `json:"opened"`         // "lab" when the address opened as a token, "contract" otherwise, "" with no address
	Note   string `json:"note,omitempty"` // why the address did not open in the lab
}

func (s *Server) openFork(w http.ResponseWriter, r *http.Request) {
	var req forkRequest
	if !decode(w, r, &req) {
		return
	}
	// A preset chain, or any chain the user's own RPC serves.
	var c *chains.Chain
	var rpcs []string
	name := "the chain"
	if strings.TrimSpace(req.Chain) != chains.Custom {
		preset, err := chains.ByKey(req.Chain)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		c, rpcs, name = &preset, preset.RPCs, preset.Name
	}
	addr := strings.TrimSpace(req.Address)
	if addr != "" && !common.IsHexAddress(addr) {
		fail(w, http.StatusBadRequest, "the address must be a 0x address")
		return
	}
	if u := strings.TrimSpace(req.RPC); u != "" {
		if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https" && p.Scheme != "ws" && p.Scheme != "wss") || p.Host == "" {
			fail(w, http.StatusBadRequest, "the RPC must be an http(s) or ws(s) URL")
			return
		}
		rpcs = []string{u}
	}
	if len(rpcs) == 0 {
		fail(w, http.StatusBadRequest, "paste the RPC URL of the chain to fork")
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.AnvilBin == "" {
		fail(w, http.StatusConflict, "Smithy needs Anvil first: download it from the start page")
		return
	}
	if s.ws != nil { // one fork at a time
		s.ws.Close()
		s.ws, s.rpc = nil, ""
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	var errs []string
	for _, rpc := range rpcs {
		ws, err := workspace.New(ctx, s.AnvilBin, c, rpc, hostOf(rpc), req.Block, s.Book)
		if err != nil {
			errs = append(errs, hostOf(rpc)+": "+redact(err.Error(), rpc))
			var wrong *workspace.WrongChainError
			if errors.As(err, &wrong) || ctx.Err() != nil {
				break
			}
			continue
		}
		s.ws, s.rpc = ws, rpc
		out := forkReply{}
		if addr != "" {
			out.Opened = "lab"
			if _, err := ws.OpenToken(ctx, common.HexToAddress(addr), common.Address{}); err != nil {
				out.Opened, out.Note = "contract", err.Error()
			}
		}
		out.State = stateOf(ws)
		reply(w, http.StatusOK, out, rpc)
		return
	}
	fail(w, http.StatusBadGateway, "could not fork "+name+" ("+strings.Join(errs, "; ")+"). Try again, or paste your own RPC.")
}

// setupReply tells the page whether anvil is there and, if not, how getting it is going.
type setupReply struct {
	Needed      bool   `json:"needed"`       // anvil is missing, so nothing can be forked yet
	ForgeNeeded bool   `json:"forge_needed"` // forge is missing, so the user's code can't be built
	Status      string `json:"status"`       // "", "downloading", "failed"
	Done        int64  `json:"done"`
	Total       int64  `json:"total"`
	Error       string `json:"error,omitempty"`
	Version     string `json:"version"`  // the Foundry release offered
	Archive     string `json:"archive"`  // its file name; empty when Foundry has none for this machine
	Dir         string `json:"dir"`      // where anvil is kept
	Platform    string `json:"platform"` // "windows/amd64"
}

func (s *Server) setupReply() setupReply {
	s.mu.Lock()
	needed, forgeNeeded := s.AnvilBin == "", s.ForgeBin == ""
	s.mu.Unlock()
	r, _ := foundry.Here()
	dir, _ := foundry.Dir()
	s.setup.mu.Lock()
	defer s.setup.mu.Unlock()
	return setupReply{
		Needed: needed, ForgeNeeded: forgeNeeded, Status: s.setup.status, Done: s.setup.done, Total: s.setup.total, Error: s.setup.err,
		Version: foundry.Version, Archive: r.Archive, Dir: dir, Platform: runtime.GOOS + "/" + runtime.GOARCH,
	}
}

func (s *Server) setupState(w http.ResponseWriter, r *http.Request) {
	reply(w, http.StatusOK, s.setupReply(), "")
}

// startSetup downloads anvil in the background, once; the page follows it with GET /api/setup.
func (s *Server) startSetup(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	have := s.AnvilBin != "" && s.ForgeBin != ""
	s.mu.Unlock()
	s.setup.mu.Lock()
	if !have && s.setup.status != "downloading" {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		s.setup.status, s.setup.done, s.setup.total, s.setup.err, s.setup.cancel = "downloading", 0, 0, "", cancel
		go s.download(ctx, cancel)
	}
	s.setup.mu.Unlock()
	reply(w, http.StatusOK, s.setupReply(), "")
}

func (s *Server) download(ctx context.Context, cancel context.CancelFunc) {
	defer cancel()
	install := s.Install
	if install == nil {
		install = foundry.Install
	}
	paths, err := install(ctx, func(done, total int64) {
		s.setup.mu.Lock()
		s.setup.done, s.setup.total = done, total
		s.setup.mu.Unlock()
	})
	if err == nil {
		if _, verr := anvil.Version(ctx, paths["anvil"]); verr != nil {
			err = fmt.Errorf("the downloaded anvil does not run: %w", verr)
		}
	}
	s.setup.mu.Lock()
	defer s.setup.mu.Unlock()
	if err != nil {
		s.setup.status, s.setup.err = "failed", err.Error()
		return
	}
	s.mu.Lock()
	if s.AnvilBin == "" {
		s.AnvilBin = paths["anvil"]
	}
	if s.ForgeBin == "" {
		s.ForgeBin = paths["forge"]
	}
	s.mu.Unlock()
	s.setup.status = ""
}

// quit stops Smithy for a page that has no terminal to press Ctrl+C in, as when the Windows
// release runs without a window.
func (s *Server) quit(w http.ResponseWriter, r *http.Request) {
	if s.Quit == nil {
		fail(w, http.StatusNotFound, "quitting from the page is off")
		return
	}
	w.WriteHeader(http.StatusNoContent)
	go s.Quit()
}

func (s *Server) closeFork(w http.ResponseWriter, r *http.Request) {
	s.Close()
	w.WriteHeader(http.StatusNoContent)
}

// withFork runs fn with the open workspace, or answers 409 when there is none.
func (s *Server) withFork(w http.ResponseWriter, fn func(ws *workspace.Workspace, rpc string)) {
	ws, rpc := s.current()
	if ws == nil {
		fail(w, http.StatusConflict, "no fork is open")
		return
	}
	fn(ws, rpc)
}

func (s *Server) openLab(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token string `json:"token"`
		Pool  string `json:"pool"` // optional: one of the token's pools; the deepest by default
	}
	if !decode(w, r, &req) {
		return
	}
	if !common.IsHexAddress(strings.TrimSpace(req.Token)) {
		fail(w, http.StatusBadRequest, "the token must be a 0x address")
		return
	}
	var pool common.Address
	if p := strings.TrimSpace(req.Pool); p != "" {
		if !common.IsHexAddress(p) {
			fail(w, http.StatusBadRequest, "the pool must be a 0x address")
			return
		}
		pool = common.HexToAddress(p)
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		if _, err := ws.OpenToken(ctx, common.HexToAddress(strings.TrimSpace(req.Token)), pool); err != nil {
			code := http.StatusBadGateway
			var nt *lab.NotTradableError
			if errors.As(err, &nt) {
				code = http.StatusUnprocessableEntity
			}
			fail(w, code, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, stateOf(ws), rpc)
	})
}

type stepsReply struct {
	Results []lab.Result `json:"results"`
	State
	Error string `json:"error,omitempty"`
}

func (s *Server) steps(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Line string `json:"line"`
	}
	if !decode(w, r, &req) {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
		defer cancel()
		results, err := ws.Steps(ctx, req.Line)
		var parse *workspace.ParseError
		if errors.As(err, &parse) {
			fail(w, http.StatusBadRequest, parse.Error())
			return
		}
		out := stepsReply{Results: results, State: stateOf(ws)}
		if err != nil {
			out.Error = err.Error()
		}
		reply(w, http.StatusOK, out, rpc)
	})
}

type noteReply struct {
	Note string `json:"note"`
	State
}

func (s *Server) undo(w http.ResponseWriter, r *http.Request) {
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		label, err := ws.Undo(r.Context())
		if err != nil {
			fail(w, http.StatusConflict, err.Error())
			return
		}
		reply(w, http.StatusOK, noteReply{"undid " + label, stateOf(ws)}, rpc)
	})
}

func (s *Server) reset(w http.ResponseWriter, r *http.Request) {
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		if err := ws.Reset(r.Context()); err != nil {
			fail(w, http.StatusBadGateway, redact(err.Error(), rpc))
			return
		}
		reply(w, http.StatusOK, noteReply{"back to the fork's first block", stateOf(ws)}, rpc)
	})
}

type loadRequest struct {
	Address      string `json:"address"`
	ABI          string `json:"abi"`           // optional: a pasted ABI
	EtherscanKey string `json:"etherscan_key"` // optional; never stored or logged
}

func (s *Server) load(w http.ResponseWriter, r *http.Request) {
	var req loadRequest
	if !decode(w, r, &req) {
		return
	}
	if !common.IsHexAddress(strings.TrimSpace(req.Address)) {
		fail(w, http.StatusBadRequest, "the contract must be a 0x address")
		return
	}
	key := strings.TrimSpace(req.EtherscanKey)
	if key == "" {
		key = os.Getenv("SMITHY_ETHERSCAN_KEY")
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		info, err := ws.Load(ctx, common.HexToAddress(strings.TrimSpace(req.Address)), contract.LoadOptions{EtherscanKey: key, PastedABI: req.ABI})
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, redactKey(redact(err.Error(), rpc), key))
			return
		}
		reply(w, http.StatusOK, info, rpc, key)
	})
}

func (s *Server) read(w http.ResponseWriter, r *http.Request) {
	var req contract.Request
	if !decode(w, r, &req) {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), time.Minute)
		defer cancel()
		out, err := ws.Read(ctx, req)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		reply(w, http.StatusOK, out, rpc)
	})
}

type sendReply struct {
	Result *contract.TxResult `json:"result"`
	State
}

func (s *Server) send(w http.ResponseWriter, r *http.Request) {
	var req contract.Request
	if !decode(w, r, &req) {
		return
	}
	s.withFork(w, func(ws *workspace.Workspace, rpc string) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		defer cancel()
		out, err := ws.Send(ctx, req)
		if err != nil {
			fail(w, http.StatusBadRequest, err.Error())
			return
		}
		reply(w, http.StatusOK, sendReply{out, stateOf(ws)}, rpc)
	})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(v); err != nil {
		fail(w, http.StatusBadRequest, "the request is not valid JSON")
		return false
	}
	return true
}

// reply writes v as JSON with every secret cut out: go-ethereum and Anvil quote URLs in their
// errors, so the whole body is redacted rather than field by field.
func reply(w http.ResponseWriter, code int, v any, rpc string, keys ...string) {
	body, err := json.Marshal(v)
	if err != nil {
		code, body = http.StatusInternalServerError, []byte(`{"error":"could not encode the answer"}`)
	}
	text := redact(string(body), rpc)
	for _, k := range keys {
		text = redactKey(text, k)
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	w.Write(bytes.TrimSpace([]byte(text)))
}

func fail(w http.ResponseWriter, code int, msg string) {
	reply(w, code, map[string]string{"error": msg}, "")
}

func redactKey(s, key string) string {
	if len(key) < 6 {
		return s
	}
	return strings.ReplaceAll(s, key, "<key>")
}

// guard refuses requests that did not come from this machine's own page. The server listens on
// 127.0.0.1, but a web page elsewhere could still reach it through the browser: a Host check stops
// DNS rebinding, and an Origin check plus a JSON-only body stops other sites posting to the API.
func guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !local(r.Host) {
			http.Error(w, "Smithy only answers on localhost", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || !local(u.Host) {
				http.Error(w, "cross-site requests are refused", http.StatusForbidden)
				return
			}
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodDelete &&
			!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
			http.Error(w, "send JSON", http.StatusUnsupportedMediaType)
			return
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func local(hostport string) bool {
	h := hostport
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		h = host
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || h == "127.0.0.1" || h == "::1"
}

var urlRe = regexp.MustCompile(`(?i)\b(?:https?|wss?)://[^\s"'<>]+`)

// redact keeps RPC keys out of everything shown: the RPC URL goes, and every other URL is cut to
// scheme://host.
func redact(s, rpc string) string {
	if s == "" {
		return s
	}
	if rpc != "" {
		s = strings.ReplaceAll(s, rpc, "<rpc>")
		if esc, err := json.Marshal(rpc); err == nil { // as it appears inside JSON text
			s = strings.ReplaceAll(s, strings.Trim(string(esc), `"`), "<rpc>")
		}
	}
	return urlRe.ReplaceAllStringFunc(s, func(m string) string {
		if u, err := url.Parse(m); err == nil && u.Host != "" {
			return u.Scheme + "://" + u.Hostname()
		}
		return "<url>"
	})
}

func hostOf(rpc string) string {
	if u, err := url.Parse(rpc); err == nil && u.Host != "" {
		return u.Hostname()
	}
	return "the RPC"
}
