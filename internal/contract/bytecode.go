package contract

import "fmt"

// Selectors lists the function selectors a contract's dispatcher compares calldata against:
// each PUSH4 that is followed, within two instructions, by EQ. Solidity and Vyper dispatchers
// both compare this way; PUSH data and the metadata at the end are skipped as data, not code.
func Selectors(code []byte) []string {
	var out []string
	seen := map[string]bool{}
	for i := 0; i < len(code); i++ {
		op := code[i]
		if op < 0x60 || op > 0x7f { // not a PUSH
			continue
		}
		size := int(op-0x60) + 1
		if op == 0x63 && i+5 < len(code) && eqSoon(code, i+5) {
			sel := fmt.Sprintf("0x%x", code[i+1:i+5])
			if sel != "0xffffffff" && sel != "0x00000000" && !seen[sel] {
				seen[sel] = true
				out = append(out, sel)
			}
		}
		i += size
	}
	return out
}

// eqSoon says whether an EQ comes at j or right after one DUPn/SWAPn at j.
func eqSoon(code []byte, j int) bool {
	if code[j] == 0x14 {
		return true
	}
	isDupSwap := code[j] >= 0x80 && code[j] <= 0x9f
	return isDupSwap && j+1 < len(code) && code[j+1] == 0x14
}
