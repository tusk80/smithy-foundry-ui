package contract

import (
	"bytes"
	"context"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"

	"github.com/tusk80/smithy-foundry-ui/internal/anvil"
)

// Proxy says where a proxy's code lives.
type Proxy struct {
	Kind           string `json:"kind"` // "EIP-1967", "EIP-1967 beacon", "EIP-1822", "EIP-1167 clone", "Safe", "OpenZeppelin legacy"
	Implementation string `json:"implementation"`
	Beacon         string `json:"beacon,omitempty"`
	Admin          string `json:"admin,omitempty"`
}

var (
	slotImpl   = common.HexToHash("0x360894a13ba1a3210667c828492db98dca3e2076cc3735a920a3ca505d382bbc") // keccak("eip1967.proxy.implementation") - 1
	slotBeacon = common.HexToHash("0xa3f0ad74e5423aebfd80d3ef4346578335a9a72aeaee59ff6cb3582b35133d50") // keccak("eip1967.proxy.beacon") - 1
	slotAdmin  = common.HexToHash("0xb53127684a568b3173ae13b9f8a6016e243e63b6e8ee1178d6a717850b5d6103") // keccak("eip1967.proxy.admin") - 1
	slot1822   = common.HexToHash("0xc5f16f0fcc639fa48a6947836d9850f504798523bf8c9a3a87d5876cf622bcf7") // keccak("PROXIABLE")
	slotOZ     = common.HexToHash("0x7050c9e0f4ca769c69bd3a8ef740bc37934f8e2c036e5a723fd8ee048ed3f8c3") // keccak("org.zeppelinos.proxy.implementation")

	clonePrefix = common.FromHex("0x363d3d373d3d3d363d73")
	cloneSuffix = common.FromHex("0x5af43d82803e903d91602b57fd5bf3")
	masterCopy  = common.FromHex("0xa619486e") // masterCopy(), answered by Safe proxies before delegating
)

// FindProxy reads the standard proxy slots and patterns. nil means the contract is not a proxy
// Smithy recognises, or its implementation has no code.
func FindProxy(ctx context.Context, n *anvil.Node, addr common.Address, code []byte) *Proxy {
	if len(code) == 45 && bytes.HasPrefix(code, clonePrefix) && bytes.HasSuffix(code, cloneSuffix) {
		impl := common.BytesToAddress(code[10:30])
		return withCode(ctx, n, &Proxy{Kind: "EIP-1167 clone", Implementation: impl.Hex()}, impl)
	}
	read := func(slot common.Hash) common.Address {
		v, err := n.Client.StorageAt(ctx, addr, slot, nil)
		if err != nil {
			return common.Address{}
		}
		return common.BytesToAddress(v)
	}
	admin := read(slotAdmin)
	adminHex := ""
	if admin != (common.Address{}) {
		adminHex = admin.Hex()
	}
	if impl := read(slotImpl); impl != (common.Address{}) {
		return withCode(ctx, n, &Proxy{Kind: "EIP-1967", Implementation: impl.Hex(), Admin: adminHex}, impl)
	}
	if beacon := read(slotBeacon); beacon != (common.Address{}) {
		out, err := n.Client.CallContract(ctx, ethereum.CallMsg{To: &beacon, Data: common.FromHex("0x5c60da1b")}, nil) // implementation()
		if err == nil && len(out) >= 32 {
			impl := common.BytesToAddress(out[:32])
			return withCode(ctx, n, &Proxy{Kind: "EIP-1967 beacon", Implementation: impl.Hex(), Beacon: beacon.Hex(), Admin: adminHex}, impl)
		}
	}
	if impl := read(slot1822); impl != (common.Address{}) {
		return withCode(ctx, n, &Proxy{Kind: "EIP-1822", Implementation: impl.Hex()}, impl)
	}
	if impl := read(slotOZ); impl != (common.Address{}) {
		return withCode(ctx, n, &Proxy{Kind: "OpenZeppelin legacy", Implementation: impl.Hex()}, impl)
	}
	if len(code) < 1200 && bytes.Contains(code, masterCopy) {
		if impl := read(common.Hash{}); impl != (common.Address{}) {
			return withCode(ctx, n, &Proxy{Kind: "Safe", Implementation: impl.Hex()}, impl)
		}
	}
	return nil
}

func withCode(ctx context.Context, n *anvil.Node, p *Proxy, impl common.Address) *Proxy {
	code, err := n.Client.CodeAt(ctx, impl, nil)
	if err != nil || len(code) == 0 {
		return nil
	}
	return p
}
