// Package chains holds the networks Smithy knows: their native coin, a Uniswap V2-style
// exchange to trade on, public RPCs to fork from, and an explorer for links.
package chains

import (
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

// Chain is one network and the exchange trades go through.
type Chain struct {
	Key      string         `json:"key"` // short name used by the API and flags: bsc, eth, base
	ID       int64          `json:"id"`
	Name     string         `json:"name"`
	Native   string         `json:"native"` // BNB, ETH
	DEX      string         `json:"dex"`
	Router   common.Address `json:"router"`
	Factory  common.Address `json:"factory"`
	Wrapped  common.Address `json:"wrapped"`
	Explorer string         `json:"explorer"` // base URL, no trailing slash
	RPCs     []string       `json:"-"`        // public RPCs, tried in order when the user gives none
}

// All are the presets, in the order the app lists them.
var All = []Chain{
	{
		Key: "bsc", ID: 56, Name: "BNB Smart Chain", Native: "BNB", DEX: "PancakeSwap V2",
		Router:   common.HexToAddress("0x10ED43C718714eb63d5aA57B78B54704E256024E"),
		Factory:  common.HexToAddress("0xcA143Ce32Fe78f1f7019d7d551a6402fC5350c73"),
		Wrapped:  common.HexToAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c"),
		Explorer: "https://bscscan.com",
		RPCs:     []string{"https://bsc-rpc.publicnode.com", "https://bsc-dataseed.bnbchain.org"},
	},
	{
		Key: "eth", ID: 1, Name: "Ethereum", Native: "ETH", DEX: "Uniswap V2",
		Router:   common.HexToAddress("0x7a250d5630B4cF539739dF2C5dAcb4c659F2488D"),
		Factory:  common.HexToAddress("0x5C69bEe701ef814a2B6a3EDD4B1652CB9cc5aA6f"),
		Wrapped:  common.HexToAddress("0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2"),
		Explorer: "https://etherscan.io",
		RPCs:     []string{"https://ethereum-rpc.publicnode.com", "https://eth.drpc.org"},
	},
	{
		Key: "base", ID: 8453, Name: "Base", Native: "ETH", DEX: "Uniswap V2",
		Router:   common.HexToAddress("0x4752ba5DBc23f44D87826276BF6Fd6b1C372aD24"),
		Factory:  common.HexToAddress("0x8909Dc15e40173Ff4699343b6eB8132c65e18eC6"),
		Wrapped:  common.HexToAddress("0x4200000000000000000000000000000000000006"),
		Explorer: "https://basescan.org",
		RPCs:     []string{"https://base-rpc.publicnode.com", "https://mainnet.base.org"},
	},
}

// ByKey finds a preset by its key or chain ID ("bsc", "56").
func ByKey(key string) (Chain, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, c := range All {
		if c.Key == key || fmt.Sprint(c.ID) == key {
			return c, nil
		}
	}
	return Chain{}, fmt.Errorf("unknown chain %q: use bsc, eth or base", key)
}

// ByID finds a preset by chain ID.
func ByID(id int64) (Chain, bool) {
	for _, c := range All {
		if c.ID == id {
			return c, true
		}
	}
	return Chain{}, false
}
