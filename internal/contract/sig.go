package contract

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/crypto"
)

// Selector is the 4-byte id of a function or error signature, as 0x-prefixed hex.
func Selector(sig string) string {
	return fmt.Sprintf("0x%x", crypto.Keccak256([]byte(sig))[:4])
}

// Topic is the 32-byte id of an event signature, as 0x-prefixed hex.
func Topic(sig string) string {
	return fmt.Sprintf("0x%x", crypto.Keccak256([]byte(sig)))
}

// methodFromSig builds an ABI method from a bare signature such as
// "swap(uint256,(address,uint24)[],bytes)". Parameter names are unknown, outputs are empty.
func methodFromSig(sig string) (abi.Method, error) {
	name, inputs, err := splitSig(sig)
	if err != nil {
		return abi.Method{}, err
	}
	frag := map[string]any{"type": "function", "name": name, "inputs": inputs, "outputs": []any{}, "stateMutability": "nonpayable"}
	if outs, ok := commonViews[sig]; ok {
		var outputs []any
		for _, t := range outs {
			outputs = append(outputs, map[string]any{"name": "", "type": t})
		}
		frag["outputs"], frag["stateMutability"] = outputs, "view"
	}
	parsed, err := parseFragments([]any{frag})
	if err != nil {
		return abi.Method{}, err
	}
	for _, m := range parsed.Methods {
		return m, nil
	}
	return abi.Method{}, fmt.Errorf("%s: no method", sig)
}

// eventFromSig builds an ABI event from a bare signature. Which parameters are indexed is not
// part of a signature, so decode tries the split that fits the log's topic count.
func eventFromSig(sig string, indexed int) (abi.Event, error) {
	name, inputs, err := splitSig(sig)
	if err != nil {
		return abi.Event{}, err
	}
	if indexed > len(inputs) {
		return abi.Event{}, fmt.Errorf("%s: %d indexed of %d", sig, indexed, len(inputs))
	}
	for i := range inputs {
		inputs[i]["indexed"] = i < indexed
	}
	frag := map[string]any{"type": "event", "name": name, "inputs": inputs}
	parsed, err := parseFragments([]any{frag})
	if err != nil {
		return abi.Event{}, err
	}
	for _, e := range parsed.Events {
		return e, nil
	}
	return abi.Event{}, fmt.Errorf("%s: no event", sig)
}

func parseFragments(frags []any) (abi.ABI, error) {
	raw, err := json.Marshal(frags)
	if err != nil {
		return abi.ABI{}, err
	}
	return abi.JSON(strings.NewReader(string(raw)))
}

// splitSig reads "name(t1,t2)" into the name and ABI JSON inputs, tuples included.
func splitSig(sig string) (string, []map[string]any, error) {
	sig = strings.TrimSpace(sig)
	open := strings.Index(sig, "(")
	if open <= 0 || !strings.HasSuffix(sig, ")") {
		return "", nil, fmt.Errorf("%q is not a signature like name(type,type)", sig)
	}
	types, err := splitTypes(sig[open+1 : len(sig)-1])
	if err != nil {
		return "", nil, fmt.Errorf("%s: %w", sig, err)
	}
	inputs := make([]map[string]any, 0, len(types))
	for _, t := range types {
		in, err := typeJSON(t)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %w", sig, err)
		}
		if names := commonNames[sig]; len(names) == len(types) {
			in["name"] = names[len(inputs)]
		}
		inputs = append(inputs, in)
	}
	return sig[:open], inputs, nil
}

// commonNames names the parameters of the best-known signatures, so a guessed Transfer reads
// Transfer(from=…, to=…, value=…) rather than arg0, arg1, arg2.
var commonNames = map[string][]string{
	"Transfer(address,address,uint256)":                     {"from", "to", "value"},
	"Approval(address,address,uint256)":                     {"owner", "spender", "value"},
	"OwnershipTransferred(address,address)":                 {"previousOwner", "newOwner"},
	"Paused(address)":                                       {"account"},
	"Unpaused(address)":                                     {"account"},
	"Upgraded(address)":                                     {"implementation"},
	"AdminChanged(address,address)":                         {"previousAdmin", "newAdmin"},
	"BeaconUpgraded(address)":                               {"beacon"},
	"Swap(address,uint256,uint256,uint256,uint256,address)": {"sender", "amount0In", "amount1In", "amount0Out", "amount1Out", "to"},
	"Sync(uint112,uint112)":                                 {"reserve0", "reserve1"},
	"Mint(address,uint256,uint256)":                         {"sender", "amount0", "amount1"},
	"Burn(address,uint256,uint256,address)":                 {"sender", "amount0", "amount1", "to"},
	"Deposit(address,uint256)":                              {"dst", "wad"},
	"Withdrawal(address,uint256)":                           {"src", "wad"},
	"ApprovalForAll(address,address,bool)":                  {"owner", "operator", "approved"},
	"RoleGranted(bytes32,address,address)":                  {"role", "account", "sender"},
	"RoleRevoked(bytes32,address,address)":                  {"role", "account", "sender"},
	"transfer(address,uint256)":                             {"to", "amount"},
	"transferFrom(address,address,uint256)":                 {"from", "to", "amount"},
	"approve(address,uint256)":                              {"spender", "amount"},
	"balanceOf(address)":                                    {"account"},
	"allowance(address,address)":                            {"owner", "spender"},
	"transferOwnership(address)":                            {"newOwner"},
	"mint(address,uint256)":                                 {"to", "amount"},
	"burn(uint256)":                                         {"amount"},
	"burnFrom(address,uint256)":                             {"account", "amount"},
	"increaseAllowance(address,uint256)":                    {"spender", "addedValue"},
	"decreaseAllowance(address,uint256)":                    {"spender", "subtractedValue"},
}

// splitTypes splits "uint256,(address,bool)[],bytes" at the top-level commas.
func splitTypes(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, nil
	}
	var out []string
	depth, start := 0, 0
	for i, r := range s {
		switch r {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unbalanced parentheses")
			}
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(s[start:i]))
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unbalanced parentheses")
	}
	return append(out, strings.TrimSpace(s[start:])), nil
}

// typeJSON turns one signature type into an ABI JSON parameter; "(a,b)[]" becomes a tuple[].
func typeJSON(t string) (map[string]any, error) {
	if !strings.HasPrefix(t, "(") {
		if _, err := abi.NewType(t, "", nil); err != nil {
			return nil, fmt.Errorf("unknown type %q", t)
		}
		return map[string]any{"name": "", "type": t}, nil
	}
	end := strings.LastIndex(t, ")")
	inner, err := splitTypes(t[1:end])
	if err != nil {
		return nil, err
	}
	comps := make([]map[string]any, 0, len(inner))
	for i, c := range inner {
		j, err := typeJSON(c)
		if err != nil {
			return nil, err
		}
		j["name"] = fmt.Sprintf("part%d", i+1) // go-ethereum needs named tuple parts
		comps = append(comps, j)
	}
	return map[string]any{"name": "", "type": "tuple" + t[end+1:], "components": comps}, nil
}

// commonViews are the read-only functions among commonFuncs, with what they return, so a
// guessed balanceOf still lands under Read and its answer is decoded. A contract could reuse
// one of these names for something that writes; Read runs as eth_call, so that costs nothing.
var commonViews = map[string][]string{
	"name()": {"string"}, "symbol()": {"string"}, "decimals()": {"uint8"}, "totalSupply()": {"uint256"},
	"balanceOf(address)": {"uint256"}, "allowance(address,address)": {"uint256"}, "owner()": {"address"},
	"getOwner()": {"address"}, "pendingOwner()": {"address"}, "paused()": {"bool"},
	"proxiableUUID()": {"bytes32"}, "masterCopy()": {"address"}, "getImplementation()": {"address"},
	"DOMAIN_SEPARATOR()": {"bytes32"}, "nonces(address)": {"uint256"}, "supportsInterface(bytes4)": {"bool"},
	"ownerOf(uint256)": {"address"}, "isApprovedForAll(address,address)": {"bool"}, "getApproved(uint256)": {"address"},
	"tokenURI(uint256)": {"string"}, "hasRole(bytes32,address)": {"bool"}, "getRoleAdmin(bytes32)": {"bytes32"},
	"DEFAULT_ADMIN_ROLE()": {"bytes32"}, "factory()": {"address"}, "WETH()": {"address"}, "token0()": {"address"},
	"token1()": {"address"}, "getReserves()": {"uint112", "uint112", "uint32"}, "getPair(address,address)": {"address"},
	"getAmountsOut(uint256,address[])": {"uint256[]"},
}

// commonFuncs are signatures known without a lookup, so the usual token, ownership and proxy
// functions are named offline.
var commonFuncs = []string{
	"name()", "symbol()", "decimals()", "totalSupply()", "balanceOf(address)", "transfer(address,uint256)",
	"transferFrom(address,address,uint256)", "approve(address,uint256)", "allowance(address,address)",
	"owner()", "getOwner()", "renounceOwnership()", "transferOwnership(address)", "pendingOwner()", "acceptOwnership()",
	"paused()", "pause()", "unpause()", "implementation()", "admin()", "upgradeTo(address)",
	"upgradeToAndCall(address,bytes)", "proxiableUUID()", "masterCopy()", "getImplementation()",
	"mint(address,uint256)", "burn(uint256)", "burnFrom(address,uint256)", "increaseAllowance(address,uint256)",
	"decreaseAllowance(address,uint256)", "DOMAIN_SEPARATOR()", "nonces(address)",
	"permit(address,address,uint256,uint256,uint8,bytes32,bytes32)", "supportsInterface(bytes4)",
	"ownerOf(uint256)", "safeTransferFrom(address,address,uint256)", "setApprovalForAll(address,bool)",
	"isApprovedForAll(address,address)", "getApproved(uint256)", "tokenURI(uint256)",
	"hasRole(bytes32,address)", "grantRole(bytes32,address)", "revokeRole(bytes32,address)", "renounceRole(bytes32,address)",
	"getRoleAdmin(bytes32)", "DEFAULT_ADMIN_ROLE()", "factory()", "WETH()", "token0()", "token1()",
	"getReserves()", "getPair(address,address)", "swap(uint256,uint256,address,bytes)", "sync()", "skim(address)",
	"getAmountsOut(uint256,address[])", "deposit()", "withdraw(uint256)",
	"swapExactETHForTokensSupportingFeeOnTransferTokens(uint256,address[],address,uint256)",
	"swapExactTokensForETHSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)",
	"swapExactTokensForTokensSupportingFeeOnTransferTokens(uint256,uint256,address[],address,uint256)",
	"swapExactETHForTokens(uint256,address[],address,uint256)", "swapExactTokensForETH(uint256,uint256,address[],address,uint256)",
	"swapExactTokensForTokens(uint256,uint256,address[],address,uint256)",
	"addLiquidityETH(address,uint256,uint256,uint256,address,uint256)",
	"Error(string)", "Panic(uint256)", "OwnableUnauthorizedAccount(address)", "OwnableInvalidOwner(address)",
	"ERC20InsufficientBalance(address,uint256,uint256)", "ERC20InsufficientAllowance(address,uint256,uint256)",
	"ERC20InvalidSender(address)", "ERC20InvalidReceiver(address)", "EnforcedPause()",
	"AccessControlUnauthorizedAccount(address,bytes32)",
}

// commonEvents are event signatures known without a lookup.
var commonEvents = []string{
	"Transfer(address,address,uint256)", "Approval(address,address,uint256)",
	"OwnershipTransferred(address,address)", "Paused(address)", "Unpaused(address)",
	"Upgraded(address)", "AdminChanged(address,address)", "BeaconUpgraded(address)",
	"Swap(address,uint256,uint256,uint256,uint256,address)", "Sync(uint112,uint112)",
	"Mint(address,uint256,uint256)", "Burn(address,uint256,uint256,address)",
	"Deposit(address,uint256)", "Withdrawal(address,uint256)", "ApprovalForAll(address,address,bool)",
	"RoleGranted(bytes32,address,address)", "RoleRevoked(bytes32,address,address)",
}

var (
	knownFuncs  = map[string]string{}
	knownEvents = map[string]string{}
)

func init() {
	for _, s := range commonFuncs {
		knownFuncs[Selector(s)] = s
	}
	for _, s := range commonEvents {
		knownEvents[Topic(s)] = s
	}
}
