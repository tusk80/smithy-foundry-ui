package contract

import (
	"encoding/json"
	"fmt"
	"math/big"
	"reflect"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
)

// Pack builds calldata for m from JSON arguments: numbers and addresses as strings or numbers,
// bools as true/false, bytes as 0x hex, arrays and tuples as JSON arrays (a tuple may also be
// an object keyed by component name). "me" as an address means the caller.
func Pack(m abi.Method, args []json.RawMessage, me common.Address) ([]byte, error) {
	data, err := packArgs(m.Inputs, args, me, m.Sig)
	if err != nil {
		return nil, err
	}
	return append(append([]byte{}, m.ID...), data...), nil
}

// packArgs ABI-encodes args, typed as JSON by the page, for inputs; what names the call in errors.
func packArgs(inputs abi.Arguments, args []json.RawMessage, me common.Address, what string) ([]byte, error) {
	if len(args) != len(inputs) {
		return nil, fmt.Errorf("%s takes %d arguments, got %d", what, len(inputs), len(args))
	}
	vals := make([]any, len(args))
	for i, in := range inputs {
		v, err := fromJSON(in.Type, args[i], me)
		if err != nil {
			name := in.Name
			if name == "" {
				name = fmt.Sprintf("argument %d", i+1)
			}
			return nil, fmt.Errorf("%s (%s): %w", name, in.Type.String(), err)
		}
		vals[i] = v
	}
	return inputs.Pack(vals...)
}

func fromJSON(t abi.Type, raw json.RawMessage, me common.Address) (any, error) {
	switch t.T {
	case abi.SliceTy, abi.ArrayTy:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			return nil, fmt.Errorf("write a list like [1, 2]")
		}
		if t.T == abi.ArrayTy && len(items) != t.Size {
			return nil, fmt.Errorf("needs exactly %d items, got %d", t.Size, len(items))
		}
		var out reflect.Value
		if t.T == abi.SliceTy {
			out = reflect.MakeSlice(t.GetType(), len(items), len(items))
		} else {
			out = reflect.New(t.GetType()).Elem()
		}
		for i, item := range items {
			v, err := fromJSON(*t.Elem, item, me)
			if err != nil {
				return nil, fmt.Errorf("item %d: %w", i+1, err)
			}
			out.Index(i).Set(reflect.ValueOf(v))
		}
		return out.Interface(), nil
	case abi.TupleTy:
		var items []json.RawMessage
		if err := json.Unmarshal(raw, &items); err != nil {
			var obj map[string]json.RawMessage
			if json.Unmarshal(raw, &obj) != nil {
				return nil, fmt.Errorf("write a tuple as a list [a, b] or an object")
			}
			for _, name := range t.TupleRawNames {
				items = append(items, obj[name])
			}
		}
		if len(items) != len(t.TupleElems) {
			return nil, fmt.Errorf("the tuple has %d parts, got %d", len(t.TupleElems), len(items))
		}
		out := reflect.New(t.GetType()).Elem()
		for i, elem := range t.TupleElems {
			v, err := fromJSON(*elem, items[i], me)
			if err != nil {
				return nil, fmt.Errorf("part %d: %w", i+1, err)
			}
			out.Field(i).Set(reflect.ValueOf(v))
		}
		return out.Interface(), nil
	}
	s, err := scalarText(raw)
	if err != nil {
		return nil, err
	}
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
	case abi.BytesTy:
		b, err := hexutil.Decode(s)
		if err != nil {
			return nil, fmt.Errorf("%q is not 0x hex", s)
		}
		return b, nil
	case abi.FixedBytesTy:
		b, err := hexutil.Decode(s)
		if err != nil || len(b) > t.Size {
			return nil, fmt.Errorf("%q is not 0x hex of at most %d bytes", s, t.Size)
		}
		out := reflect.New(t.GetType()).Elem()
		reflect.Copy(out, reflect.ValueOf(b))
		return out.Interface(), nil
	case abi.UintTy, abi.IntTy:
		n, ok := new(big.Int).SetString(strings.ReplaceAll(s, "_", ""), 0)
		if !ok {
			return nil, fmt.Errorf("%q is not a whole number", s)
		}
		if t.T == abi.UintTy && n.Sign() < 0 {
			return nil, fmt.Errorf("%q is negative", s)
		}
		if (t.T == abi.UintTy && n.BitLen() > t.Size) || (t.T == abi.IntTy && n.BitLen() >= t.Size) {
			return nil, fmt.Errorf("%q does not fit a %s", s, t.String())
		}
		return sized(n, t), nil
	}
	return nil, fmt.Errorf("type %s is not supported", t.String())
}

// scalarText reads a JSON string, number or bool as text.
func scalarText(raw json.RawMessage) (string, error) {
	var v any
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.UseNumber()
	if err := d.Decode(&v); err != nil {
		return "", fmt.Errorf("missing value")
	}
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x), nil
	case json.Number:
		return x.String(), nil
	case bool:
		return fmt.Sprint(x), nil
	}
	return "", fmt.Errorf("expected a single value")
}

// sized converts n to the Go type go-ethereum packs for an integer of t's size.
func sized(n *big.Int, t abi.Type) any {
	v := reflect.New(t.GetType()).Elem()
	switch v.Kind() {
	case reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		v.SetUint(n.Uint64())
		return v.Interface()
	case reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		v.SetInt(n.Int64())
		return v.Interface()
	}
	return n
}

// Value is one decoded parameter for the page.
type Value struct {
	Name  string `json:"name,omitempty"`
	Type  string `json:"type"`
	Value any    `json:"value"` // string, bool, or a list of Values for arrays and tuples
}

// Values decodes data with args into display values.
func Values(args abi.Arguments, data []byte) ([]Value, error) {
	vals, err := args.UnpackValues(data)
	if err != nil {
		return nil, err
	}
	return named(args, vals), nil
}

func named(args abi.Arguments, vals []any) []Value {
	out := make([]Value, 0, len(vals))
	for i, v := range vals {
		if i >= len(args) {
			break
		}
		out = append(out, Value{Name: args[i].Name, Type: args[i].Type.String(), Value: display(args[i].Type, v)})
	}
	return out
}

func display(t abi.Type, v any) any {
	rv := reflect.ValueOf(v)
	switch t.T {
	case abi.SliceTy, abi.ArrayTy:
		out := make([]Value, rv.Len())
		for i := range out {
			out[i] = Value{Type: t.Elem.String(), Value: display(*t.Elem, rv.Index(i).Interface())}
		}
		return out
	case abi.TupleTy:
		out := make([]Value, len(t.TupleElems))
		for i, e := range t.TupleElems {
			out[i] = Value{Name: t.TupleRawNames[i], Type: e.String(), Value: display(*e, rv.Field(i).Interface())}
		}
		return out
	case abi.AddressTy:
		return v.(common.Address).Hex()
	case abi.BoolTy:
		return v
	case abi.StringTy:
		return v
	case abi.BytesTy:
		return hexutil.Encode(v.([]byte))
	case abi.FixedBytesTy:
		b := make([]byte, rv.Len())
		reflect.Copy(reflect.ValueOf(b), rv)
		return hexutil.Encode(b)
	}
	return fmt.Sprint(v) // integers: *big.Int and sized ints print in decimal
}

// Words splits return data that has no known ABI into 32-byte words.
func Words(data []byte) []Value {
	var out []Value
	for i := 0; i+32 <= len(data); i += 32 {
		out = append(out, Value{Type: "bytes32", Value: hexutil.Encode(data[i : i+32])})
	}
	if r := len(data) % 32; r != 0 {
		out = append(out, Value{Type: "bytes", Value: hexutil.Encode(data[len(data)-r:])})
	}
	return out
}
