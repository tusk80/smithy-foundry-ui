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
	fmt.Printf("pair    %s on %s, holding %s %s and %s W%s\n", i.Pair, i.DEX, i.PoolToken, i.Symbol, i.PoolNative, i.Native)
	if i.Owner != "" {
		fmt.Printf("owner   %s\n", i.Owner)
	}
	fmt.Printf("fork    block %d, trading as %s\n\n", i.Block, i.Wallet)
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
