package main

import (
	"fmt"

	"github.com/tusk80/smithy-foundry-ui/internal/lab"
	"github.com/tusk80/smithy-foundry-ui/internal/steps"
)

func printInfo(i lab.Info) {
	label := i.Symbol
	if i.Name != "" {
		label = i.Name + " (" + i.Symbol + ")"
	}
	fmt.Printf("token   %s %s on %s\n", label, i.Token, i.Chain)
	fmt.Printf("pool    %s on %s, holding %s %s and %s %s\n", i.Pool, market(i.DEX, i.Fee, i.Paired), i.PoolToken, i.Symbol, i.PoolPaired, i.Paired)
	if i.Via != "" {
		fmt.Printf("route   %s -> %s -> %s\n", i.Native, i.Via, i.Symbol)
	}
	if i.Owner != "" {
		fmt.Printf("owner   %s\n", i.Owner)
	}
	fmt.Printf("fork    block %d, trading as %s\n", i.Block, i.Wallet)
	if len(i.Pools) > 1 {
		fmt.Println("others  deepest first, pick one with -pool:")
		shown := 0
		for _, p := range i.Pools {
			if p.Address == i.Pool || shown == 5 {
				continue
			}
			shown++
			fmt.Printf("        %s %s, holding %s %s's worth\n", p.Address, market(p.DEX, p.Fee, p.Paired), p.Depth, i.Native)
		}
		if more := len(i.Pools) - 1 - shown; more > 0 {
			fmt.Printf("        and %d more\n", more)
		}
	}
	fmt.Println()
}

// market names a pool's exchange, fee tier and pairing: "PancakeSwap V3 0.25%, paired with USDT".
func market(dex, fee, paired string) string {
	if fee != "" {
		dex += " " + fee
	}
	return dex + ", paired with " + paired
}

func printResult(i lab.Info, r lab.Result) {
	sym := i.Symbol
	if sym == "" {
		sym = "tokens"
	}
	status := "ok"
	switch {
	case r.Reverted:
		status = "REVERTED"
	case r.Error != "":
		status = "not run"
	case !r.OK:
		status = "FAILED"
	}
	line := fmt.Sprintf("  %-20s %-8s", r.Step, status)
	if r.Got != "" {
		in, out := sym, i.Native
		switch r.Kind {
		case steps.KindBuy:
			in, out = i.Native, sym
		case steps.KindTransfer:
			out = sym
		}
		line += fmt.Sprintf(" %s %s -> %s %s", r.Paid, in, r.Got, out)
	}
	if r.TaxPct != nil {
		line += fmt.Sprintf(", tax %.2f%%", *r.TaxPct)
	}
	fmt.Println(line)
	pad := "                                "
	for _, s := range []string{r.Why, r.Error, r.Note} {
		if s != "" {
			fmt.Println(pad + s)
		}
	}
	for _, m := range r.Moves {
		fmt.Printf("%s  %s %s: %s -> %s\n", pad, m.Amount, sym, m.From, m.To)
	}
	worth := ""
	if r.Worth != "" {
		worth = fmt.Sprintf(" (worth %s %s)", r.Worth, i.Native)
	}
	fmt.Printf("%sholding %s %s%s, %s\n", pad, r.Held, sym, worth, r.Clock)
}
