package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

// Built is a contract compiled from the user's own code.
type Built struct {
	Name     string          // "MyToken"
	File     string          // "src/MyToken.sol"
	ABI      json.RawMessage // its ABI JSON
	Bytecode []byte          // creation code, without constructor arguments
	Runtime  []byte          // the code it leaves at its address, for putting at another one
}

// FromSource is what the contract panel calls a contract whose ABI came from the user's code.
const FromSource = "your build"

// PrepareDeploy checks a deployment of c by from, with its constructor's arguments and, for a
// payable constructor, value in whole coins.
func (b *Book) PrepareDeploy(c *Built, args []json.RawMessage, from, value string) (*Prepared, error) {
	if len(c.Bytecode) == 0 {
		return nil, fmt.Errorf("%s has no bytecode to deploy: it is an interface or an abstract contract", c.Name)
	}
	if !common.IsHexAddress(from) {
		return nil, errors.New("the deployer must be a 0x address")
	}
	parsed, err := abi.JSON(strings.NewReader(string(c.ABI)))
	if err != nil {
		return nil, fmt.Errorf("%s's ABI does not parse: %w", c.Name, err)
	}
	p := &Prepared{From: common.HexToAddress(from), Create: c}
	if p.Value, err = coins(value); err != nil {
		return nil, err
	}
	if p.Value.Sign() > 0 && !parsed.Constructor.IsPayable() {
		return nil, fmt.Errorf("%s's constructor is not payable, so it can't be sent coins", c.Name)
	}
	packed, err := packArgs(parsed.Constructor.Inputs, args, p.From, "the constructor")
	if err != nil {
		return nil, err
	}
	p.Data = append(append([]byte{}, c.Bytecode...), packed...)
	var shown []string
	for _, a := range args {
		s, err := scalarText(a)
		if err != nil {
			s = string(a)
		}
		shown = append(shown, s)
	}
	p.Label = "deploy " + c.Name + "(" + strings.Join(shown, ", ") + ")"
	return p, nil
}

// Remember keeps a build's ABI for addr, where it was deployed or its code was put, so the
// contract panel opens addr with it.
func (b *Book) Remember(addr common.Address, c *Built) {
	parsed, err := abi.JSON(strings.NewReader(string(c.ABI)))
	if err != nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.built == nil {
		b.built = map[common.Address]*verified{}
	}
	b.built[addr] = &verified{ABI: parsed, Raw: c.ABI, Name: c.Name, From: FromSource}
}

func (b *Book) builtAt(addr common.Address) *verified {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.built[addr]
}
