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
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/chains"
	"github.com/tusk80/smithy-foundry-ui/internal/contract"
	"github.com/tusk80/smithy-foundry-ui/internal/server"
	"github.com/tusk80/smithy-foundry-ui/internal/workspace"
)

var version = "dev"

func main() {
	addr := flag.String("addr", "127.0.0.1:8420", "where the web app listens (keep it on 127.0.0.1)")
	anvilBin := flag.String("anvil-bin", "anvil", "path to the anvil binary")
	noOpen := flag.Bool("no-open", false, "do not open the browser")
	chain := flag.String("chain", "bsc", "terminal mode: bsc, eth or base")
	rpc := flag.String("rpc", os.Getenv("SMITHY_RPC"), "terminal mode: RPC URL to fork (default: a public RPC for the chain)")
	block := flag.Uint64("block", 0, "terminal mode: fork at this block (needs an archive RPC); 0 = latest")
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
	if _, err := exec.LookPath(*anvilBin); err != nil {
		fmt.Fprintln(os.Stderr, "smithy needs Foundry's anvil on PATH: install Foundry from https://getfoundry.sh, or pass -anvil-bin")
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	if flag.NArg() == 0 {
		err = serve(ctx, *addr, *anvilBin, !*noOpen)
	} else {
		err = terminal(ctx, *anvilBin, *chain, *rpc, *block, flag.Args())
	}
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, addr, anvilBin string, open bool) error {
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
	s := &server.Server{AnvilBin: anvilBin}
	defer s.Close()
	srv := &http.Server{Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	url := "http://" + l.Addr().String()
	fmt.Printf("Smithy %s is running on %s (Ctrl+C to stop)\n", version, url)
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

func terminal(ctx context.Context, anvilBin, chainKey, rpc string, block uint64, args []string) error {
	c, err := chains.ByKey(chainKey)
	if err != nil {
		return err
	}
	if !common.IsHexAddress(args[0]) {
		return fmt.Errorf("%q is not a token address", args[0])
	}
	if rpc == "" {
		rpc = c.RPCs[0]
	}
	clean := func(s string) string { return strings.ReplaceAll(s, rpc, "<rpc>") }
	fmt.Printf("forking %s...\n", c.Name)
	ws, err := workspace.New(ctx, anvilBin, c, rpc, "", block, contract.NewBook())
	if err != nil {
		return errors.New(clean(err.Error()))
	}
	defer ws.Close()
	opening, cancel := context.WithTimeout(ctx, 2*time.Minute)
	sess, err := ws.OpenToken(opening, common.HexToAddress(args[0]))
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
	in := bufio.NewScanner(os.Stdin)
	for {
		fmt.Print("> ")
		if !in.Scan() {
			return nil
		}
		line := strings.TrimSpace(in.Text())
		switch strings.ToLower(line) {
		case "":
			continue
		case "quit", "exit", "q":
			return nil
		}
		do(line)
	}
}
