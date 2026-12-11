// Command smithy is a local lab for poking at contracts on an Anvil fork.
//
// With no arguments it serves the web app on http://127.0.0.1:8420 and opens it:
//
//	smithy
//
// With a token it runs steps in the terminal instead:
//
//	smithy -chain bsc 0xToken buy 0.1, sell 40%, wait 1d, sell all
//	smithy -chain base -rpc https://my-node 0xToken      (type steps at the prompt)
//
// Nothing leaves the fork: every write goes to a local Anvil, never to a real chain.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/foundry"
	"github.com/tusk80/smithy-foundry-ui/internal/server"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

// version is set by the release build (-X main.version=v0.4.3). A `go install ...@v0.4.3` build
// has no ldflags, so it falls back to the module version Go records in the binary.
var version = "dev"

func init() {
	if version != "dev" {
		return
	}
	if bi, ok := debug.ReadBuildInfo(); ok && strings.HasPrefix(bi.Main.Version, "v") {
		version = bi.Main.Version
	}
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8420", "where the web app listens (keep it on 127.0.0.1)")
	anvilBin := flag.String("anvil-bin", "anvil", "path to the anvil binary")
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	chain := flag.String("chain", "bsc", "terminal mode: "+chains.Keys())
	rpc := flag.String("rpc", os.Getenv("SMITHY_RPC"), "terminal mode: RPC URL to fork (default: a public RPC for the chain)")
	block := flag.Uint64("block", 0, "terminal mode: fork at this block (needs an archive RPC); 0 = latest")
	pool := flag.String("pool", "", "terminal mode: trade in this pool of the token (default: its deepest)")
	showVersion := flag.Bool("version", false, "print the version")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: smithy [flags]                       web app on -addr")
		fmt.Fprintln(os.Stderr, "       smithy [flags] 0xToken [steps]       steps in the terminal")
		flag.PrintDefaults()
	}
	flag.Parse()
	if *showVersion {
		fmt.Println("smithy", version)
		return
	}
	// Started again while it runs, as by a second double-click: show the one already running.
	if flag.NArg() == 0 && running(*addr) {
		if !*noOpen {
			openBrowser("http://" + *addr)
		}
		fmt.Println("Smithy is already running on http://" + *addr)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Without anvil the web app still starts, and its page offers to download it; terminal mode
	// can't run without it.
	bin, err := findAnvil(*anvilBin)
	if err != nil && (flag.NArg() > 0 || *anvilBin != "anvil") {
		fail(err)
	}
	var anvilVersion string
	if bin != "" {
		if anvilVersion, err = anvil.Version(ctx, bin); err != nil {
			fail(err)
		}
		if anvil.Outdated(anvilVersion) {
			fmt.Fprintf(os.Stderr, "warning: anvil %s is older than the Foundry %d.x Smithy is tested with; run `foundryup` if forks or traces fail\n", anvilVersion, anvil.Tested)
		}
	}

	if flag.NArg() == 0 {
		err = serve(ctx, *addr, bin, anvilVersion, !*noOpen)
	} else {
		err = terminal(ctx, bin, *chain, *rpc, *block, *pool, flag.Args())
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fail(err)
	}
}

// fail prints why Smithy stopped and exits. When smithy.exe was double-clicked, its window would
// close before anyone could read that, so it waits for Enter first.
func fail(err error) {
	fmt.Fprintln(os.Stderr, err)
	if !hasConsole() { // the Windows release runs without a window: say it in a message box
		alert(err.Error())
	} else if ownConsole() {
		fmt.Fprint(os.Stderr, "\nPress Enter to close this window.")
		bufio.NewReader(os.Stdin).ReadString('\n')
	}
	os.Exit(1)
}

// running reports whether a Smithy already answers on addr.
func running(addr string) bool {
	c := &http.Client{Timeout: time.Second}
	res, err := c.Get("http://" + addr + "/api/chains")
	if err != nil {
		return false
	}
	defer res.Body.Close()
	return res.StatusCode == http.StatusOK && strings.HasPrefix(res.Header.Get("Content-Type"), "application/json")
}

// findAnvil finds Foundry's anvil: as given, on PATH, next to smithy itself, where foundryup
// installs it (~/.foundry/bin, which is often not on PATH, on Windows especially), or where
// Smithy's page downloaded it.
func findAnvil(bin string) (string, error) {
	if p, err := exec.LookPath(bin); err == nil {
		return p, nil
	}
	if bin != "anvil" {
		return "", fmt.Errorf("-anvil-bin %s: no such program", bin)
	}
	if p, ok := findTool("anvil"); ok {
		return p, nil
	}
	return "", errors.New("Smithy needs Foundry's anvil and could not find it. Start smithy with no arguments and its page offers to download it, or install Foundry from https://getfoundry.sh")
}

// findTool looks for one of Foundry's programs in the places findAnvil names.
func findTool(tool string) (string, bool) {
	if p, err := exec.LookPath(tool); err == nil {
		return p, true
	}
	name := tool
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, ".foundry", "bin"))
	}
	for _, d := range dirs {
		if p, err := exec.LookPath(filepath.Join(d, name)); err == nil {
			return p, true
		}
	}
	return foundry.Installed(tool)
}

func serve(ctx context.Context, addr, anvilBin, anvilVersion string, open bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if host != "127.0.0.1" && host != "localhost" && host != "::1" {
		return fmt.Errorf("refusing to listen on %s: anyone who reached it could use your RPC; keep -addr on 127.0.0.1", host)
	}
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return fmt.Errorf("listen on %s (is Smithy already running?): %w", addr, err)
	}
	ctx, quit := context.WithCancel(ctx)
	defer quit()
	forgeBin, _ := findTool("forge")
	s := &server.Server{AnvilBin: anvilBin, ForgeBin: forgeBin, Quit: quit}
	defer s.Close()
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	url := "http://" + l.Addr().String()
	if anvilVersion == "" {
		fmt.Printf("Smithy %s is running on %s (Ctrl+C to stop). It needs Foundry's anvil: the page offers to download it, or install Foundry from https://getfoundry.sh\n", version, url)
	} else {
		fmt.Printf("Smithy %s is running on %s with anvil %s (Ctrl+C to stop)\n", version, url, anvilVersion)
	}
	if ownConsole() {
		fmt.Println("Keep this window open while you use Smithy; closing it stops Smithy.")
	}
	if open {
		openBrowser(url)
	}
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		srv.Shutdown(shut)
	}()
	if err := srv.Serve(l); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	fmt.Println("\nstopped; the fork is gone")
	return nil
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	cmd.Start() // no browser is fine: the URL is printed
}

func terminal(ctx context.Context, anvilBin, chainKey, rpc string, block uint64, pool string, args []string) error {
	c, err := chains.ByKey(chainKey)
	if err != nil {
		return err
	}
	if !common.IsHexAddress(args[0]) {
		return fmt.Errorf("%q is not a token address", args[0])
	}
	if pool != "" && !common.IsHexAddress(pool) {
		return fmt.Errorf("-pool %q is not an address", pool)
	}
	if rpc == "" {
		rpc = c.RPCs[0]
	}
	clean := func(s string) string { return strings.ReplaceAll(s, rpc, "<rpc>") }
	fmt.Printf("forking %s...\n", c.Name)
	ws, err := workspace.New(ctx, anvilBin, &c, rpc, "", block, contract.NewBook())
	if err != nil {
		return errors.New(clean(err.Error()))
	}
	defer ws.Close()
	opening, cancel := context.WithTimeout(ctx, 2*time.Minute)
	sess, err := ws.OpenToken(opening, common.HexToAddress(args[0]), common.HexToAddress(pool))
	cancel()
	if err != nil {
		return errors.New(clean(err.Error()))
	}
	printInfo(sess.Info)
	do := func(line string) {
		step, cancel := context.WithTimeout(ctx, 3*time.Minute)
		defer cancel()
		results, err := ws.Steps(step, line)
		for _, r := range results {
			printResult(sess.Info, r)
		}
		if err != nil {
			fmt.Println("  " + clean(err.Error()))
		}
	}
	if len(args) > 1 {
		do(strings.Join(args[1:], " "))
		return nil
	}
	fmt.Println(`steps: buy 0.1 | sell 40% | sell all | sell 1000 tokens | transfer 10% | wait 1h | wait 1d |`)
	fmt.Println(`       as owner call setSellFee(uint256) 25 | undo | reset | status     (several on a line work; "quit" ends)`)
	return prompt(ctx, os.Stdin, os.Stdout, do)
}

// prompt reads lines of steps from in and runs each with do until "quit", the end of input, or
// ctx ends. Input is read on its own goroutine so Ctrl+C ends the prompt at once, rather than
// after the next Enter, and Smithy can go on to stop its Anvil.
func prompt(ctx context.Context, in io.Reader, out io.Writer, do func(line string)) error {
	lines := make(chan string)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(in)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-ctx.Done():
				return
			}
		}
	}()
	for {
		fmt.Fprint(out, "> ")
		var line string
		select {
		case <-ctx.Done():
			fmt.Fprintln(out)
			return nil
		case l, ok := <-lines:
			if !ok {
				return nil
			}
			line = strings.TrimSpace(l)
		}
		switch strings.ToLower(line) {
		case "":
			continue
		case "quit", "exit", "q":
			return nil
		}
		do(line)
	}
}
