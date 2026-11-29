// Package steps reads the lab's step language: "buy 0.1, sell 40%, wait 1d, sell all".
package steps

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/evm"
)

// Kinds of step.
const (
	KindBuy      = "buy"
	KindSell     = "sell"
	KindTransfer = "transfer"
	KindWait     = "wait"
	KindCall     = "call"
	KindUndo     = "undo"
	KindReset    = "reset"
	KindStatus   = "status"
)

// Step is one parsed instruction.
type Step struct {
	Kind    string
	Native  *big.Int // buy: wei of the native coin
	Percent *big.Rat // sell, transfer: share of the held balance, 0 < p <= 100; nil when Tokens is set
	Tokens  *big.Rat // sell, transfer: whole tokens, scaled by decimals when run
	Seconds int64    // wait
	As      string   // call: "owner" or an address
	Sig     string   // call: "setTax(uint256)"
	Args    []string // call: the arguments as typed
	Text    string   // the step as shown: "buy 0.1", "sell 40%", "wait 1d"
}

// keywords maps each word that starts a step to its kind. "but" is the typo people make
// ("but 0.1"). No one-letter words, so "wait 30 s" and "wait 2 w" read as units.
var keywords = map[string]string{
	"buy": KindBuy, "but": KindBuy,
	"sell":     KindSell,
	"transfer": KindTransfer, "send": KindTransfer,
	"wait": KindWait, "skip": KindWait, "warp": KindWait,
	"as": KindCall, "call": KindCall,
	"undo": KindUndo, "back": KindUndo,
	"reset": KindReset, "restart": KindReset,
	"status": KindStatus, "balance": KindStatus, "bal": KindStatus,
}

// maxBuyWei caps one buy at 1,000 of the native coin, so a typo with three more zeros fails here.
var maxBuyWei = new(big.Int).Mul(big.NewInt(1000), big.NewInt(1e18))

const maxWait = 365 * 24 * 3600

// Parse reads a line of steps. Steps may be separated by commas, semicolons, "then" or new lines,
// or just follow each other: "buy 0.1 sell 40 sell 2" is three steps. A bare number after sell is
// a percentage of what is held.
func Parse(line string) ([]Step, error) {
	words := split(line)
	var steps []Step
	for i := 0; i < len(words); {
		w := strings.ToLower(words[i])
		if w == "then" || w == "and" {
			i++
			continue
		}
		kind, ok := keywords[w]
		if !ok {
			return nil, fmt.Errorf("%q is not a step: start each step with buy, sell, transfer, wait, call, undo, reset or status", words[i])
		}
		j := i + 1
		for j < len(words) && !startsStep(words[j], w, words[i+1:j]) {
			j++
		}
		st, err := parseStep(kind, w, words[i+1:j])
		if err != nil {
			return nil, err
		}
		steps = append(steps, st)
		i = j
	}
	if len(steps) == 0 {
		return nil, fmt.Errorf("no steps: try \"buy 0.1, sell 40%%, sell all\"")
	}
	return steps, nil
}

// startsStep says whether w ends the step that first began. In "as owner call f()", call belongs to as.
func startsStep(w, first string, so []string) bool {
	lw := strings.ToLower(w)
	if lw == "then" || lw == "and" {
		return true
	}
	if keywords[lw] == "" {
		return false
	}
	return !(first == "as" && lw == "call" && len(so) == 1)
}

// split breaks a line into words; commas inside parentheses stay, so "f(uint256,address)" is one word.
func split(line string) []string {
	var b strings.Builder
	depth := 0
	for _, r := range line {
		switch {
		case r == '(':
			depth++
		case r == ')':
			depth--
		case (r == ',' && depth == 0) || r == ';' || r == '\n' || r == '\r' || r == '\t':
			r = ' '
		}
		b.WriteRune(r)
	}
	return strings.Fields(b.String())
}

func parseStep(kind, word string, args []string) (Step, error) {
	low := make([]string, len(args))
	for i, a := range args {
		low[i] = strings.ToLower(a)
	}
	switch kind {
	case KindUndo, KindReset, KindStatus:
		if len(args) > 0 {
			return Step{}, fmt.Errorf("%s takes nothing after it", kind)
		}
		return Step{Kind: kind, Text: kind}, nil
	case KindBuy:
		return parseBuy(low)
	case KindSell, KindTransfer:
		return parseAmount(kind, low)
	case KindWait:
		return parseWait(low)
	case KindCall:
		return parseCall(word, args)
	}
	return Step{}, fmt.Errorf("unknown step %s", kind)
}

// nativeUnits are the words a buy may name its coin with; every buy is in the chain's native coin.
var nativeUnits = map[string]bool{"bnb": true, "eth": true, "pol": true, "matic": true, "native": true}

func parseBuy(args []string) (Step, error) {
	st := Step{Kind: KindBuy}
	if len(args) == 1 {
		args = splitUnit(args[0])
	}
	if len(args) == 0 || len(args) > 2 || (len(args) == 2 && !nativeUnits[args[1]]) {
		return st, fmt.Errorf("buy takes an amount of the chain's coin: \"buy 0.1\"")
	}
	amt, ok := new(big.Rat).SetString(args[0])
	if !ok || amt.Sign() <= 0 {
		return st, fmt.Errorf("buy %s: not an amount above zero", args[0])
	}
	wei := new(big.Rat).Mul(amt, new(big.Rat).SetInt(big.NewInt(1e18)))
	st.Native = new(big.Int).Quo(wei.Num(), wei.Denom())
	if st.Native.Sign() == 0 {
		return st, fmt.Errorf("buy %s: smaller than one wei", args[0])
	}
	if st.Native.Cmp(maxBuyWei) > 0 {
		return st, fmt.Errorf("buy %s: one buy is at most 1000", args[0])
	}
	st.Text = "buy " + trimRat(amt)
	return st, nil
}

// parseAmount reads a sell's or a transfer's amount: "40%", "40", "all", "1000 tokens".
func parseAmount(kind string, args []string) (Step, error) {
	st := Step{Kind: kind}
	if len(args) == 1 {
		switch args[0] {
		case "all", "max", "everything":
			st.Percent, st.Text = big.NewRat(100, 1), kind+" all"
			return st, nil
		}
		args = splitUnit(args[0])
	}
	if len(args) == 0 || len(args) > 2 {
		return st, fmt.Errorf("%s takes a percentage of what you hold (\"%s 40%%\", \"%s all\") or a token amount (\"%s 1000 tokens\")", kind, kind, kind, kind)
	}
	amt, ok := new(big.Rat).SetString(args[0])
	if !ok || amt.Sign() <= 0 {
		return st, fmt.Errorf("%s %s: not an amount above zero", kind, args[0])
	}
	unit := "%"
	if len(args) == 2 {
		unit = args[1]
	}
	switch unit {
	case "%", "pct", "percent":
		if amt.Cmp(big.NewRat(100, 1)) > 0 {
			return st, fmt.Errorf("%s %s%%: at most 100%% of what you hold", kind, args[0])
		}
		st.Percent, st.Text = amt, kind+" "+trimRat(amt)+"%"
		if amt.Cmp(big.NewRat(100, 1)) == 0 {
			st.Text = kind + " all"
		}
	case "t", "tok", "token", "tokens":
		st.Tokens, st.Text = amt, kind+" "+trimRat(amt)+" tokens"
	default:
		return st, fmt.Errorf("%s %s %s: use %% or tokens", kind, args[0], unit)
	}
	return st, nil
}

var waitUnits = map[string]int64{
	"s": 1, "sec": 1, "secs": 1, "second": 1, "seconds": 1,
	"m": 60, "min": 60, "mins": 60, "minute": 60, "minutes": 60,
	"h": 3600, "hr": 3600, "hrs": 3600, "hour": 3600, "hours": 3600,
	"d": 86400, "day": 86400, "days": 86400,
	"w": 604800, "week": 604800, "weeks": 604800,
}

func parseWait(args []string) (Step, error) {
	st := Step{Kind: KindWait}
	if len(args) == 1 {
		args = splitUnit(args[0])
	}
	if len(args) == 0 || len(args) > 2 {
		return st, fmt.Errorf("wait takes a time: \"wait 10m\", \"wait 1d\"")
	}
	n, err := strconv.ParseFloat(args[0], 64)
	if err != nil || n <= 0 {
		return st, fmt.Errorf("wait %s: not a time above zero", args[0])
	}
	unit := int64(1)
	if len(args) == 2 {
		u, ok := waitUnits[args[1]]
		if !ok {
			return st, fmt.Errorf("wait %s %s: use s, m, h, d or w", args[0], args[1])
		}
		unit = u
	}
	secs := n * float64(unit)
	if secs < 1 || secs > maxWait {
		return st, fmt.Errorf("wait: between one second and a year")
	}
	st.Seconds = int64(secs)
	st.Text = "wait " + duration(st.Seconds)
	return st, nil
}

// parseCall reads "as owner call setTax(uint256) 50", "as 0xabc… call pause()" or
// "call setTax(uint256) 50" (as the owner).
func parseCall(word string, args []string) (Step, error) {
	st := Step{Kind: KindCall, As: "owner"}
	usage := fmt.Errorf("call takes a function and its arguments: \"as owner call setSellFee(uint256) 25\" or \"call pause()\"")
	if word == "as" {
		if len(args) < 3 || strings.ToLower(args[1]) != "call" {
			return st, usage
		}
		who := strings.ToLower(args[0])
		if who != "owner" && !common.IsHexAddress(who) {
			return st, fmt.Errorf("as %s: say owner or an address", args[0])
		}
		st.As, args = who, args[2:]
	}
	if len(args) == 0 || !strings.Contains(args[0], "(") || !strings.HasSuffix(args[0], ")") {
		return st, usage
	}
	st.Sig, st.Args = args[0], args[1:]
	if _, _, err := evm.ParseSig(st.Sig); err != nil {
		return st, err
	}
	st.Text = strings.TrimSpace("as " + short(st.As) + " call " + st.Sig + " " + strings.Join(st.Args, " "))
	return st, nil
}

func short(who string) string {
	if len(who) == 42 {
		return who[:6] + "…" + who[38:]
	}
	return who
}

// splitUnit splits "0.1bnb" into ["0.1", "bnb"] and "40%" into ["40", "%"].
func splitUnit(w string) []string {
	i := strings.IndexFunc(w, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
	if i <= 0 {
		return []string{w}
	}
	return []string{w[:i], w[i:]}
}

// trimRat prints an amount the way it was typed: no trailing zeros.
func trimRat(r *big.Rat) string {
	return strings.TrimSuffix(strings.TrimRight(r.FloatString(18), "0"), ".")
}

// duration prints seconds in the largest unit that divides them: "90s" as "1m30s", "1d".
func duration(secs int64) string {
	for _, u := range []struct {
		n    int64
		name string
	}{{604800, "w"}, {86400, "d"}, {3600, "h"}, {60, "m"}} {
		if secs%u.n == 0 {
			return strconv.FormatInt(secs/u.n, 10) + u.name
		}
	}
	return (time.Duration(secs) * time.Second).String()
}
