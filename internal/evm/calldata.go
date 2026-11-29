package evm

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

// ParseSig reads "setFees(uint256,address)" into its name and argument types.
func ParseSig(sig string) (name string, args abi.Arguments, err error) {
	open := strings.Index(sig, "(")
	if open <= 0 || !strings.HasSuffix(sig, ")") {
		return "", nil, fmt.Errorf("%s: write a function as name(type,type)", sig)
	}
	name = sig[:open]
	inner := strings.TrimSpace(sig[open+1 : len(sig)-1])
	if inner == "" {
		return name, nil, nil
	}
	for _, t := range strings.Split(inner, ",") {
		typ, err := abi.NewType(strings.TrimSpace(t), "", nil)
		if err != nil {
			return "", nil, fmt.Errorf("%s: %q is not a type Smithy can send", sig, t)
		}
		switch typ.T {
		case abi.AddressTy, abi.UintTy, abi.IntTy, abi.BoolTy, abi.StringTy:
		default:
			return "", nil, fmt.Errorf("%s: arguments can be address, uint, int, bool or string", sig)
		}
		args = append(args, abi.Argument{Type: typ})
	}
	return name, args, nil
}

// PackCall builds calldata for sig with the typed arguments. "me" as an address is the trading wallet.
func PackCall(sig string, raw []string, me common.Address) ([]byte, error) {
	_, args, err := ParseSig(sig)
	if err != nil {
		return nil, err
	}
	if len(raw) != len(args) {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", sig, len(args), len(raw))
	}
	vals := make([]any, len(args))
	for i, a := range args {
		v, err := argValue(a.Type, raw[i], me)
		if err != nil {
			return nil, fmt.Errorf("argument %d: %w", i+1, err)
		}
		vals[i] = v
	}
	data, err := args.Pack(vals...)
	if err != nil {
		return nil, err
	}
	canonical := sig[:strings.Index(sig, "(")] + "("
	for i, a := range args {
		if i > 0 {
			canonical += ","
		}
		canonical += a.Type.String()
	}
	canonical += ")"
	return append(crypto.Keccak256([]byte(canonical))[:4], data...), nil
}

func argValue(t abi.Type, s string, me common.Address) (any, error) {
	switch t.T {
	case abi.AddressTy:
		if strings.EqualFold(s, "me") {
			return me, nil
		}
		if !common.IsHexAddress(s) {
			return nil, fmt.Errorf("%q is not an address", s)
		}
		return common.HexToAddress(s), nil
	case abi.BoolTy:
		switch strings.ToLower(s) {
		case "true", "1", "yes":
			return true, nil
		case "false", "0", "no":
			return false, nil
		}
		return nil, fmt.Errorf("%q is not true or false", s)
	case abi.StringTy:
		return s, nil
	case abi.UintTy, abi.IntTy:
		n, ok := new(big.Int).SetString(s, 0)
		if !ok {
			return nil, fmt.Errorf("%q is not a whole number", s)
		}
		if t.T == abi.UintTy && n.Sign() < 0 {
			return nil, fmt.Errorf("%q is negative", s)
		}
		if n.BitLen() > t.Size {
			return nil, fmt.Errorf("%q does not fit a %s", s, t.String())
		}
		return sized(n, t), nil
	}
	return nil, fmt.Errorf("unsupported type %s", t.String())
}

// sized converts n to the Go type go-ethereum packs for an integer of t's size.
func sized(n *big.Int, t abi.Type) any {
	if t.Size > 64 {
		return n
	}
	unsigned := t.T == abi.UintTy
	switch t.Size {
	case 8:
		if unsigned {
			return uint8(n.Uint64())
		}
		return int8(n.Int64())
	case 16:
		if unsigned {
			return uint16(n.Uint64())
		}
		return int16(n.Int64())
	case 32:
		if unsigned {
			return uint32(n.Uint64())
		}
		return int32(n.Int64())
	case 64:
		if unsigned {
			return n.Uint64()
		}
		return n.Int64()
	}
	return n
}
