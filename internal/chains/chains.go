// Package chains holds the networks Smithy knows: their native coin, the exchanges a token can
// trade on, the stablecoins a trade can route through, public RPCs to fork from, and an explorer
// for links.
package chains

import (
	"fmt"
	"strings"

	"github.com/ethereum/go-ethereum/common"
)

// Kinds of exchange, by how their pools are found, quoted and traded.
const (
	// V2 is a Uniswap V2-style exchange: one pair per two tokens, quoted by the router's
	// getAmountsOut and traded with its fee-on-transfer swap functions.
	V2 = "v2"
	// V3 is a Uniswap V3-style exchange: one pool per two tokens and fee tier, quoted by QuoterV2
	// and traded through a SwapRouter02-style router (Uniswap SwapRouter02, PancakeSwap Smart Router).
	V3 = "v3"
)

// DEX is one exchange on a chain.
type DEX struct {
	Name    string         `json:"name"` // "PancakeSwap V3"
	Kind    string         `json:"kind"` // V2 or V3
	Router  common.Address `json:"router"`
	Factory common.Address `json:"factory"`
	Quoter  common.Address `json:"quoter,omitempty"` // V3: QuoterV2
	Fees    []uint32       `json:"fees,omitempty"`   // V3: fee tiers in millionths (3000 is 0.3%)
}

// Coin is an ERC-20 a trade can route through.
type Coin struct {
	Symbol   string         `json:"symbol"`
	Address  common.Address `json:"address"`
	Decimals int            `json:"decimals"`
}

// Chain is one network.
type Chain struct {
	Key      string         `json:"key"` // short name used by the API and flags: bsc, eth, base, arb, pol
	ID       int64          `json:"id"`
	Name     string         `json:"name"`
	Native   string         `json:"native"` // BNB, ETH, POL
	Wrapped  common.Address `json:"wrapped"`
	DEXes    []DEX          `json:"dexes"`    // where the trade lab looks for a token's pools
	Stables  []Coin         `json:"stables"`  // what a token may be paired with besides the wrapped coin
	Explorer string         `json:"explorer"` // base URL, no trailing slash
	RPCs     []string       `json:"-"`        // public RPCs, tried in order when the user gives none
}

// Uniswap's V3 fee tiers, and PancakeSwap's (0.25% instead of 0.3%).
var (
	uniswapFees = []uint32{100, 500, 3000, 10000}
	pancakeFees = []uint32{100, 500, 2500, 10000}
)

var (
	// Uniswap V3 has the same addresses on Ethereum, Arbitrum and Polygon.
	uniV3Factory = common.HexToAddress("0x1F98431c8aD98523631AE4a59f267346ea31F984")
	uniV3Quoter  = common.HexToAddress("0x61fFE014bA17989E743c5F6cB21bF9697530B21e")
	uniV3Router  = common.HexToAddress("0x68b3465833fb72A70ecDF485E0e4C7bD8665Fc45")
)

// All are the presets, in the order the app lists them.
var All = []Chain{
	{
		Key: "bsc", ID: 56, Name: "BNB Smart Chain", Native: "BNB",
		Wrapped: common.HexToAddress("0xbb4CdB9CBd36B01bD1cBaEBF2De08d9173bc095c"),
		DEXes: []DEX{
			{
				Name: "PancakeSwap V2", Kind: V2,
				Router:  common.HexToAddress("0x10ED43C718714eb63d5aA57B78B54704E256024E"),
				Factory: common.HexToAddress("0xcA143Ce32Fe78f1f7019d7d551a6402fC5350c73"),
			},
			{
				Name: "PancakeSwap V3", Kind: V3, Fees: pancakeFees,
				Router:  common.HexToAddress("0x13f4EA83D0bd40E75C8222255bc855a974568Dd4"),
				Factory: common.HexToAddress("0x0BFbCF9fa4f9C56B0F40a671Ad40E0805A091865"),
				Quoter:  common.HexToAddress("0xB048Bbc1Ee6b733FFfCFb9e9CeF7375518e25997"),
			},
		},
		Stables: []Coin{
			{"USDT", common.HexToAddress("0x55d398326f99059fF775485246999027B3197955"), 18},
			{"USDC", common.HexToAddress("0x8AC76a51cc950d9822D68b83fE1Ad97B32Cd580d"), 18},
		},
		Explorer: "https://bscscan.com",
		RPCs:     []string{"https://bsc-rpc.publicnode.com", "https://bsc-dataseed.bnbchain.org"},
	},
	{
		Key: "eth", ID: 1, Name: "Ethereum", Native: "ETH",
		Wrapped: common.HexToAddress("0xC02aaA39b223FE8D0A0e5C4F27eAD9083C756Cc2"),
		DEXes: []DEX{
			{
				Name: "Uniswap V2", Kind: V2,
				Router:  common.HexToAddress("0x7a250d5630B4cF539739dF2C5dAcb4c659F2488D"),
				Factory: common.HexToAddress("0x5C69bEe701ef814a2B6a3EDD4B1652CB9cc5aA6f"),
			},
			{Name: "Uniswap V3", Kind: V3, Fees: uniswapFees, Router: uniV3Router, Factory: uniV3Factory, Quoter: uniV3Quoter},
		},
		Stables: []Coin{
			{"USDC", common.HexToAddress("0xA0b86991c6218b36c1d19D4a2e9Eb0cE3606eB48"), 6},
			{"USDT", common.HexToAddress("0xdAC17F958D2ee523a2206206994597C13D831ec7"), 6},
		},
		Explorer: "https://etherscan.io",
		RPCs:     []string{"https://ethereum-rpc.publicnode.com", "https://eth.drpc.org"},
	},
	{
		Key: "base", ID: 8453, Name: "Base", Native: "ETH",
		Wrapped: common.HexToAddress("0x4200000000000000000000000000000000000006"),
		DEXes: []DEX{
			{
				Name: "Uniswap V2", Kind: V2,
				Router:  common.HexToAddress("0x4752ba5DBc23f44D87826276BF6Fd6b1C372aD24"),
				Factory: common.HexToAddress("0x8909Dc15e40173Ff4699343b6eB8132c65e18eC6"),
			},
			{
				Name: "Uniswap V3", Kind: V3, Fees: uniswapFees,
				Router:  common.HexToAddress("0x2626664c2603336E57B271c5C0b26F421741e481"),
				Factory: common.HexToAddress("0x33128a8fC17869897dcE68Ed026d694621f6FDfD"),
				Quoter:  common.HexToAddress("0x3d4e44Eb1374240CE5F1B871ab261CD16335B76a"),
			},
		},
		Stables: []Coin{
			{"USDC", common.HexToAddress("0x833589fCD6eDb6E08f4c7C32D4f71b54bdA02913"), 6},
		},
		Explorer: "https://basescan.org",
		RPCs:     []string{"https://base-rpc.publicnode.com", "https://mainnet.base.org"},
	},
	{
		Key: "arb", ID: 42161, Name: "Arbitrum One", Native: "ETH",
		Wrapped: common.HexToAddress("0x82aF49447D8a07e3bd95BD0d56f35241523fBab1"),
		DEXes: []DEX{
			{
				Name: "SushiSwap V2", Kind: V2,
				Router:  common.HexToAddress("0x1b02dA8Cb0d097eB8D57A175b88c7D8b47997506"),
				Factory: common.HexToAddress("0xc35DADB65012eC5796536bD9864eD8773aBc74C4"),
			},
			{Name: "Uniswap V3", Kind: V3, Fees: uniswapFees, Router: uniV3Router, Factory: uniV3Factory, Quoter: uniV3Quoter},
		},
		Stables: []Coin{
			{"USDC", common.HexToAddress("0xaf88d065e77c8cC2239327C5EDb3A432268e5831"), 6},
			{"USDT", common.HexToAddress("0xFd086bC7CD5C481DCC9C85ebE478A1C0b69FCbb9"), 6},
		},
		Explorer: "https://arbiscan.io",
		RPCs:     []string{"https://arbitrum-one-rpc.publicnode.com", "https://arb1.arbitrum.io/rpc"},
	},
	{
		Key: "pol", ID: 137, Name: "Polygon", Native: "POL",
		Wrapped: common.HexToAddress("0x0d500B1d8E8eF31E21C99d1Db9A6444d3ADf1270"),
		DEXes: []DEX{
			{
				Name: "QuickSwap V2", Kind: V2,
				Router:  common.HexToAddress("0xa5E0829CaCEd8fFDD4De3c43696c57F7D7A678ff"),
				Factory: common.HexToAddress("0x5757371414417b8C6CAad45bAeF941aBc7d3Ab32"),
			},
			{Name: "Uniswap V3", Kind: V3, Fees: uniswapFees, Router: uniV3Router, Factory: uniV3Factory, Quoter: uniV3Quoter},
		},
		Stables: []Coin{
			{"USDC", common.HexToAddress("0x3c499c542cEF5E3811e1192ce70d8cC03d5c3359"), 6},
			{"USDT", common.HexToAddress("0xc2132D05D31c914a87C6611C10748AEb04B58e8F"), 6},
		},
		Explorer: "https://polygonscan.com",
		RPCs:     []string{"https://polygon-bor-rpc.publicnode.com", "https://polygon-rpc.com"},
	},
}

// aliases are other names people type for a chain.
var aliases = map[string]string{
	"bnb": "bsc", "ethereum": "eth", "mainnet": "eth", "arbitrum": "arb", "arb1": "arb",
	"polygon": "pol", "matic": "pol",
}

// Keys lists the preset keys for messages: "bsc, eth, base, arb or pol".
func Keys() string {
	keys := make([]string, len(All))
	for i, c := range All {
		keys[i] = c.Key
	}
	return strings.Join(keys[:len(keys)-1], ", ") + " or " + keys[len(keys)-1]
}

// ByKey finds a preset by its key, an alias or its chain ID ("bsc", "arbitrum", "56").
func ByKey(key string) (Chain, error) {
	key = strings.ToLower(strings.TrimSpace(key))
	if k, ok := aliases[key]; ok {
		key = k
	}
	for _, c := range All {
		if c.Key == key || fmt.Sprint(c.ID) == key {
			return c, nil
		}
	}
	return Chain{}, fmt.Errorf("unknown chain %q: use %s", key, Keys())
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

// FirstDEX is the chain's first exchange of a kind.
func (c Chain) FirstDEX(kind string) (DEX, bool) {
	for _, d := range c.DEXes {
		if d.Kind == kind {
			return d, true
		}
	}
	return DEX{}, false
}

// WrappedCoin is the wrapped native coin as a Coin: WBNB, WETH, WPOL.
func (c Chain) WrappedCoin() Coin {
	return Coin{Symbol: "W" + c.Native, Address: c.Wrapped, Decimals: 18}
}

// Coin finds the wrapped coin or a stablecoin by address.
func (c Chain) Coin(a common.Address) (Coin, bool) {
	if a == c.Wrapped {
		return c.WrappedCoin(), true
	}
	for _, s := range c.Stables {
		if s.Address == a {
			return s, true
		}
	}
	return Coin{}, false
}

// Custom is the key of a chain forked from the user's own RPC that has no preset.
const Custom = "custom"

// known names other EVM chains and their coins, so a fork of one reads well. They have no
// exchanges for the trade lab; the contract panel and the fork tools work on any chain.
var known = map[int64][2]string{
	10: {"OP Mainnet", "ETH"}, 25: {"Cronos", "CRO"}, 97: {"BNB Smart Chain Testnet", "tBNB"},
	100: {"Gnosis", "xDAI"}, 130: {"Unichain", "ETH"}, 146: {"Sonic", "S"}, 204: {"opBNB", "BNB"},
	250: {"Fantom", "FTM"}, 1101: {"Polygon zkEVM", "ETH"}, 5000: {"Mantle", "MNT"},
	8217: {"Kaia", "KAIA"}, 17000: {"Holesky", "ETH"}, 42220: {"Celo", "CELO"},
	43114: {"Avalanche C-Chain", "AVAX"}, 59144: {"Linea", "ETH"}, 80002: {"Polygon Amoy", "POL"},
	80094: {"Berachain", "BERA"}, 81457: {"Blast", "ETH"}, 84532: {"Base Sepolia", "ETH"},
	421614: {"Arbitrum Sepolia", "ETH"}, 534352: {"Scroll", "ETH"}, 560048: {"Hoodi", "ETH"},
	11155111: {"Sepolia", "ETH"},
}

// ForID is the preset for a chain ID, or a chain with no exchanges for any other: named from a
// short list of well-known chains, or "Chain 1234" with its coin called "coin".
func ForID(id int64) Chain {
	if c, ok := ByID(id); ok {
		return c
	}
	c := Chain{Key: Custom, ID: id, Name: fmt.Sprintf("Chain %d", id), Native: "coin"}
	if k, ok := known[id]; ok {
		c.Name, c.Native = k[0], k[1]
	}
	return c
}
