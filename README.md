# Smithy

**Handle hot contracts without getting burned.** Made by [ChainK9](https://chaink9.com).

Smithy lets you test any smart contract on a private copy of a real blockchain, running on your own
computer. Paste a contract address and Smithy copies the chain locally with Foundry's Anvil. Then,
from a web page, you can buy and sell a token, call any function as any wallet, move time forward, and
undo any step. Nothing you do touches the real chain or costs real money. That means you can find out,
for example, whether a token lets you buy but never sell before anyone puts money into it.

![Smithy on a live BSC honeypot: the buy and the transfer go through, the sale reverts in the router, and Sell is struck through](docs/demo.gif)

## What you can do with it

- **Trade a token step by step** (the trade lab). Type `buy 0.1, sell 40%, wait 1d, sell all`. After
  each step you see what you paid, what you got, the hidden tax the token took, every token transfer,
  and the gas used. If a step fails, you see which contract refused and why. Smithy finds the token's
  deepest pool, on a V2 or V3 exchange, paired with the chain's coin or a stablecoin.
- **Call any contract** (the contract panel). Smithy finds the contract's functions, even when the code
  is not verified, and gives you a form for each one. Call it as your test wallet, the owner, or any
  address, and see what changed.
- **Change the fork itself** (the Fork tab). Give any address any amount of a coin or token, read and
  write storage slots, replace a contract's code, mine blocks, move the clock, save the whole fork to
  a file and load it back, and see every transaction mined on it.
- **Undo anything.** Every step, call and change is saved, so you can go back one at a time or to the
  very start.

The trade lab works on BNB Smart Chain, Ethereum, Base, Arbitrum and Polygon. The contract panel and
the Fork tab work on any EVM chain you have an RPC for.

## Quick start

1. Install [Foundry](https://getfoundry.sh) 1.x (Smithy uses its `anvil`) and [Go](https://go.dev/dl/) 1.25 or newer.
2. Install and start Smithy:

   ```sh
   go install github.com/tusk80/smithy-foundry-ui/cmd/smithy@latest
   smithy
   ```

3. Your browser opens `http://127.0.0.1:8420`. Pick a chain, paste a token or contract address and
   press **Start the fork**.

A token with a trading pool opens in the trade lab, and anything else opens in the contract panel. If
you don't want to install Go, download a ready-made binary for Windows, macOS or Linux from the
[releases page](https://github.com/tusk80/smithy-foundry-ui/releases).

**No Foundry yet?** Smithy needs Foundry's `anvil`. If it can't find one (on PATH, next to Smithy, or in
`~/.foundry/bin`), its page offers to download it: Foundry's official release for your computer, from
Foundry's GitHub releases, checked against the SHA-256 Foundry publishes with it. Smithy keeps only
`anvil`, in its own cache folder, and uses it from then on.

**On Windows**, double-click `smithy.exe`: it runs in the background, with no window, and opens your
browser. Double-click it again to reopen the page, and use **Quit Smithy** at the bottom of the page to
stop it. If it can't start, a message box says why.

Smithy uses a free public RPC by default. Public RPCs can be slow, so for speed, or to copy the chain
at an older block, paste your own RPC URL under **RPC and block**. It stays on your machine and is
never shown in full. To fork another chain, pick **Other chain** and paste its RPC: Smithy reads the
chain ID and names the chain if it knows it.

## Words used here

| Word | Meaning |
| --- | --- |
| Fork | A local copy of a real chain. It starts identical to the real one, and from then on only you change it. |
| Pool | A contract holding two tokens that people trade against each other, such as a token and WBNB. |
| V2, V3 | The two common kinds of exchange. A V2 pool spreads its money over every price; a V3 pool puts it in price ranges and charges one of a few fees (a "fee tier"). |
| Anvil | The Foundry tool that runs the fork. Smithy starts and stops it for you. |
| RPC | The web address Smithy reads the real chain from. |
| Tax | The share a token takes for itself when you buy, sell or send it. |
| Honeypot | A scam token you can buy but can't sell. |
| Revert | A transaction that failed and changed nothing. Contracts usually give a reason. |
| Impersonate | Send a transaction as any address without its private key. This only works on a fork. |
| Snapshot | A saved state of the fork, used for undo. |

## Example: catching a honeypot

On 28 November 2026 a new BSC token called BNBunnies had about 8 WBNB in its PancakeSwap pool, and its
owner had been "renounced" (set to the zero address), which usually reads as a sign of safety. Here is
what Smithy found in a few seconds:

```text
$ smithy -chain bsc 0xFB2cDc96A9540511376faaEeDa27CF3813c809b2 buy 0.1, sell 40%, transfer 10%
token   BNBunnies (BNBunnies) 0xFB2cDc96A9540511376faaEeDa27CF3813c809b2 on BNB Smart Chain
pool    0x8237cDc98884fBfe0325359a60bDdf7aC761022C on PancakeSwap V2, paired with WBNB, holding 601334486349.709854 BNBunnies and 8.481785 WBNB
owner   0x0000000000000000000000000000000000000000
fork    block 136316406, trading as 0xDFd85C4C41fBA170A2466A079F0880d1c2A23340

  buy 0.1              ok       0.1 BNB -> 6989777658.975032 BNBunnies, tax 0.00%
  sell 40%             REVERTED
                                in the router: "PancakeLibrary: INSUFFICIENT_INPUT_AMOUNT"
                                the pool received none of the tokens sold: the token kept or redirected them (a 100% sell tax or a blocked transfer)
  transfer 10%         ok       698978830.685503 BNBunnies -> 698978830.685503 BNBunnies, tax 0.00%
```

In plain words: buying works and costs nothing extra. Sending tokens to another wallet works too. But
every sale fails, because the pool never receives the tokens you sell.

The contract panel shows why. The token is a proxy (an EIP-1967 proxy), so its code can still be
swapped even though `owner()` says nobody owns it. Sending 1,000 tokens to the pool "succeeds", and the
token even logs a `Transfer` of 0 to the pool. But the balance changes show the 1,000 tokens landing
in an unrelated wallet, `0x09828E8c9Eef23850b0bF618CBDE5E40c0D0DfB1`. Renouncing ownership did not make
this token safe.

New tokens change fast, so this address may behave differently today. To replay this exact moment,
fork at block 136316406 with an archive RPC: `-block 136316406 -rpc <your archive RPC>`.

## The trade lab

### Which pool

When you open a token, Smithy asks every exchange listed for the chain whether it has a pool for
the token: a V2 pair, and a V3 pool in each fee tier, against the wrapped coin and against each
stablecoin.

| Chain | `-chain` | Exchanges | Paired with |
| --- | --- | --- | --- |
| BNB Smart Chain | `bsc` | PancakeSwap V2, PancakeSwap V3 | WBNB, USDT, USDC |
| Ethereum | `eth` | Uniswap V2, Uniswap V3 | WETH, USDC, USDT |
| Base | `base` | Uniswap V2, Uniswap V3 | WETH, USDC |
| Arbitrum One | `arb` | SushiSwap V2, Uniswap V3 | WETH, USDC, USDT |
| Polygon | `pol` | QuickSwap V2, Uniswap V3 | WPOL, USDC, USDT |

Pools are ranked by depth: how much a pool holds of the coin it pairs the token with, valued in the
chain's coin. The lab trades in the deepest one, because a trade moves its price least. The token strip
at the top of the lab lists the others, deepest first, and you can switch to any of them; in the terminal,
pass `-pool`.
Your steps so far stay on the fork and can still be undone.

A token paired with a stablecoin is traded through the stablecoin's own pool with the wrapped coin on
the same exchange: `buy 0.1` on a USDT pool spends 0.1 BNB on USDT, then the USDT on the token.

**Taxed tokens on V3.** A V3 pool checks that it received every token it was promised, so it refuses a
sale when the token takes a cut on the way in. Real sellers hit the same wall. The lab says so, and if
the token also has a V2 pool, which accepts taxed sales, it suggests switching there to measure the tax.

### Steps

Type steps in the bar, or click the buttons under it. Put several steps on one line, separated by
commas.

| Step | What it does |
| --- | --- |
| `buy 0.1` | Spend 0.1 of the chain's coin (BNB, ETH or POL) on the token |
| `sell 40%` · `sell all` · `sell 1000 tokens` | Sell part of what you hold, or an exact amount |
| `transfer 10%` | Send tokens to a new wallet and check how many arrive (finds a transfer tax) |
| `wait 1d` · `wait 30m` · `wait 2w` | Move the fork's clock forward |
| `as owner call setSellFee(uint256) 99` | Call a function as the token's owner |
| `as 0xAddr call pause()` | Call a function as any address |
| `undo` · `reset` | Undo the last step, or go back to the start |
| `status` | Show what you hold and what it is worth now |

In a call, `me` means your test wallet, for example `as owner call excludeFromFee(address,bool) me true`.

After each step you see:

- **Paid and received**, next to what the pool promised for that trade (its quote).
- **Tax**: how much of the quote did not arrive. 0.00% means the token took nothing.
- **Token transfers** in the transaction, with known addresses named, so you can see where a tax went.
- **Why it failed**, if it did: the contract that refused and its reason.
- Gas, the transaction hash, the fork's clock, and what your tokens are worth now.

## Checking a token before you buy?

The trade lab checks a token by hand, one step at a time. To run every check at once, use
[ChainK9](https://chaink9.com), from the people who make Smithy. It forks the chain and really buys and
sells the token, moves the clock forward and sells again, and tries the owner's powers as the owner, on
BNB Chain, Ethereum, Base and Arc: dozens of checks in one scan. Paste an address on the site, or call
it from a trading bot or an AI agent through its API.

For a token on BNB Smart Chain, Ethereum or Base, the trade lab and the contract panel link to its
ChainK9 report.

## The contract panel

Paste any contract address and press **Load**. Smithy works out what the contract is:

- **Its functions (the ABI)** come from [Sourcify](https://sourcify.dev), from Etherscan if you add an
  API key (one Etherscan V2 key covers every chain), or from an ABI you paste (a plain ABI or a Foundry
  artifact).
- **Proxies** are followed to the real code behind them: EIP-1967 (transparent and UUPS), beacon
  proxies, EIP-1822, the older OpenZeppelin slot, EIP-1167 clones and Safe wallets.
- **Unverified contracts** still get a function list. Smithy reads the function IDs (selectors) out of
  the bytecode and looks up their names in the
  [Sourcify signature database](https://docs.sourcify.dev/docs/api/#signature-database) or
  4byte.directory. Guessed names are marked. If no name is found, you can type a signature yourself
  and Smithy checks it matches.

Functions are grouped into **Read**, **Write**, and **Not sure** (guessed functions where the bytecode
doesn't say if they write). For each one you can:

- **Read** or **Simulate**: run it without changing the fork, and see the answer or the error.
- **Send on the fork**: really run it on the fork as the wallet you picked, with no key needed. You see
  what it returned, the call tree (every contract it touched), decoded events, token and coin balance
  changes, and every storage slot it wrote.
- Send **raw calldata** for anything the list doesn't cover.

How to type arguments: numbers as text (on a token, a `×10^18` button turns whole tokens into raw
units), `me` for the caller's address, and lists or tuples as JSON (`[1, 2]`, `["0x…", 3000, true]`).

You can call as the **test wallet** (given 1000 of the chain's coin), the **lab wallet** (the trade
lab's wallet, with what it bought), the contract's **owner**, or **any address**. Errors are always
decoded: `require` messages, panic codes with their meaning (for example "division or modulo by
zero"), and custom errors with their arguments.

## Your own code

In the Contract tab, **From your code** builds Solidity on your computer with Foundry's `forge`: give
the path of a `.sol` file, a folder of them, or a Foundry project, or choose a single file. In a
Foundry project, imports and remappings work as usual. The build goes to a temporary folder, so
nothing is written into your project, and test and script files are left out. Then, for each contract:

- **Deploy it new** on the fork, with its constructor's arguments, as the test wallet or any address.
  The deployment shows its events, balance and storage changes like any call, and joins the undo
  history.
- **Read a contract with it**: open a contract already on the fork with your build's ABI, so an
  unverified contract whose source you have gets its functions, events and errors named.
- **Put it at an address**: replace a live contract's code with yours, keeping its storage and
  balance, to run your version on its real state. The constructor does not run there, so values it
  sets, such as immutables, stay empty.

Contracts from your code open in the contract panel marked **your build**. If `forge` isn't
installed, Smithy offers the same download as for Anvil. Contracts that need external libraries
linked are not supported yet.

## The Fork tab

Tools that change the fork directly, the way Anvil's cheat codes do. Each change joins the undo
history next to your trade steps and contract calls, and the trade lab's step list shows it.

| Tool | What it does |
| --- | --- |
| **Balances** | Gives an address an exact amount of the chain's coin or of any ERC-20. For a token, Smithy finds the storage slot its `balanceOf` reads (from `eth_createAccessList`, then the usual mapping layouts), writes it, and checks `balanceOf` agrees. The total supply is left alone. Tokens that compute balances (reflection or rebasing tokens) can't be set this way. |
| **Storage** | Reads or writes any slot of any contract. Give a mapping key and Smithy works out the slot of `mapping[key]` for you. The contract panel and every later call see the new value. |
| **Code** | Replaces the code at an address with another contract's code or pasted bytecode, keeping its storage and balance. |
| **Blocks and the clock** | Mines empty blocks a chosen number of seconds apart, or jumps the clock to a later date. |
| **State file** | Saves every account the fork has touched or changed (code, storage, balances) to a JSON file, and loads one back over the fork, this one or a new one. It is Anvil's own format, so `anvil --load-state` reads it too. |
| **Blocks on this fork** | Every transaction mined since the fork started, newest first, with addresses and functions named. |

## Terminal mode

Give Smithy a token address and it runs in the terminal instead of the browser. With steps after the
address, it runs them and exits. Without steps, it gives you a prompt (Ctrl+C quits).

```sh
smithy -chain bsc 0xToken buy 0.1, sell 40%, wait 1d, sell all
smithy -chain base -rpc https://your-node 0xToken
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-chain` | `bsc` | `bsc`, `eth`, `base`, `arb` or `pol` |
| `-rpc` | a public RPC | RPC to fork from (also `SMITHY_RPC`) |
| `-block` | latest | Fork at this block (needs an archive RPC) |
| `-pool` | the deepest | Trade in this pool of the token (the others are printed when it opens) |
| `-addr` | `127.0.0.1:8420` | Where the web app listens. Smithy refuses anything but localhost. |
| `-anvil-bin` | `anvil` | Path to the Anvil program |
| `-no-open` | off | Don't open the browser |

`SMITHY_ETHERSCAN_KEY` gives the contract panel an Etherscan key without typing it in the page.

## How it works

```text
 browser (React)  ── JSON over HTTP, 127.0.0.1 only ──>  smithy (one Go program)
                                                           │  JSON-RPC: snapshots, impersonation,
                                                           │  time travel, debug_traceTransaction
                                                           v
                                                         anvil --fork-url <your RPC>   (started by Smithy)
                                                           │  read only: data is fetched when needed
                                                           v
                                                         the real chain
```

- **One program.** The React app is built into the Go program, so there is nothing else to run. Smithy
  starts Anvil when you open a fork and stops it when you close Smithy.
- **Finding pools** asks each exchange's factory (`getPair`, `getPool` per fee tier), side by side.
  Depth is the pool's balance of the coin it pairs the token with; a stablecoin balance is valued
  through the exchange's own pool between the stablecoin and the wrapped coin.
- **Trades on V2** go through the exchange's router, using the swap functions made for taxed tokens.
  So a taxed trade still goes through, and the tax shows up as the gap between the quote and what
  arrived.
- **Trades on V3** go through the exchange's SwapRouter02-style router (Uniswap SwapRouter02,
  PancakeSwap Smart Router). A buy is one `exactInput` with the coin attached, which the router wraps;
  a sale is `exactInput` paid to the router, then `unwrapWETH9` to your wallet, in one `multicall`.
  Quotes come from the exchange's QuoterV2.
- **No private keys.** The trading wallet is a new address given coins with `anvil_setBalance`, and
  every transaction is sent with `anvil_impersonateAccount`.
- **Undo** saves a snapshot (`evm_snapshot`) before every step and goes back to it (`evm_revert`).
- **Wait** mines blocks with `anvil_mine`, so both the clock and the block number move forward.
- **Failure reasons** come from Anvil's `debug_traceTransaction` call tree. Smithy follows the failed
  calls down to the first contract that refused and decodes its reason.
- **Contract calls** use the `callTracer` for the call tree, the `prestateTracer` for storage and coin
  balance changes, and `Transfer` events for token balance changes.
- **One history for everything.** When Anvil goes back to a snapshot it drops every later one, so the
  trade lab, the contract panel and the Fork tab share one undo list.
- **Fork tools** use Anvil's own methods: `anvil_setBalance`, `anvil_setStorageAt`, `anvil_setCode`,
  `anvil_mine`, `evm_setNextBlockTimestamp`, `anvil_dumpState` and `anvil_loadState`. A tool that fails
  halfway is rolled back to the snapshot taken before it.

### Safety

- Smithy only writes to its own local fork. It never signs or sends anything to a real chain.
- The server listens on 127.0.0.1 only, and refuses requests from other websites (it checks the `Host`
  and `Origin` headers), so a web page can't control it through your browser.
- Your RPC URL never appears in the page or in error messages. An Etherscan key stays in your browser's
  local storage, is sent only to Smithy, and is removed from every answer.
- The only outside calls go to your RPC (through Anvil), Sourcify, the signature databases and, if you
  add a key, Etherscan. They receive contract addresses and function IDs, nothing else.

## Limits

- The trade lab trades on the exchanges in the table above. Uniswap V4, Aerodrome and Velodrome,
  Curve, and launchpad bonding curves are not covered yet, and a route passes through one stablecoin at
  most.
- A V3 pool's depth counts all the money in it, including price ranges far from the current price.
- One fork at a time. The trade lab needs one of the five chains above; on any other chain it has no
  exchanges to trade on.
- A state file only holds accounts the fork has touched. Load it into a fork of the same chain: Smithy
  can't tell which chain a file came from.
- A guessed function (from unverified bytecode) has no known return types, except the common token and
  ownership functions, so its answer shows as raw hex.
- Public RPCs can be slow or rate limited. If opening a fork fails, paste your own RPC.

## Development

```sh
# the Go side
gofmt -l . && go vet ./... && go test ./...

# fork tests: deploy the test tokens on a BSC fork with V2 and V3 pools, trade them and call them,
# trade CAKE's PancakeSwap V3 pools, and use every fork tool (needs anvil and forge)
SMITHY_FORK_RPC=https://bsc-rpc.publicnode.com go test ./internal/workspace/ -v

# live checks, read only: every preset address against its real chain, and a buy and sale of a real
# token in each kind of pool, simulated with eth_simulateV1 on the public RPCs (no Anvil needed)
SMITHY_LIVE=1 go test ./internal/chains/ ./internal/dex/ -run Live -v

# the web app with hot reload (run `go run ./cmd/smithy -no-open` next to it)
cd web && npm ci && npm run dev

# rebuild the web app that is built into the Go program, after changing web/
cd web && npm run build
```

The test tokens in [`testdata/fixtures`](testdata/fixtures) are small Solidity contracts made for the
tests: a clean token, a 5% buy / 10% sell tax token, a honeypot that blocks sales, a token whose owner
can switch on a 100% sell fee, a vault with tuples and custom errors, and a proxy in front of it. The
fork tests check that Smithy reports exactly what each one is built to do, and that undo and reset put
everything back.

| Folder | What is in it |
| --- | --- |
| `cmd/smithy` | Flags, the web server, terminal mode |
| `internal/anvil` | Start Anvil, send as any address, snapshots, time travel |
| `internal/chains` | Chain settings: exchanges, wrapped coin, stablecoins, public RPCs, explorer |
| `internal/dex` | Find a token's pools, rank them, quote, buy and sell through V2 and V3 routers |
| `internal/steps` | Reads the step language (`buy 0.1, sell 40%`) |
| `internal/lab` | The trade lab: runs steps on a token and measures tax |
| `internal/contract` | The contract panel: ABIs, proxies, selectors, calls, traces, state changes |
| `internal/workspace` | One fork: the lab, the loaded contracts, the fork tools and the shared undo history |
| `internal/forktest` | Test helpers: fork BSC, build and deploy the test tokens |
| `internal/evm` | ABI calls, calldata, failure reasons, token transfers |
| `internal/server` | The local JSON API and the built-in web app |
| `web/` | The React + Vite + TypeScript app |

## Roadmap

Smithy aims to cover the whole Foundry toolkit in one app. Each release is finished before the next
starts.

- **Release 1, trade lab** (done): fork, trade, see tax and failures, undo.
- **Release 2, contract panel** (done): any contract's functions, proxies, unverified code, calls as
  anyone, decoded traces, events and storage changes.
- **Release 1.1, more pools** (done): Uniswap and PancakeSwap V3, the deepest pool, routes through
  stablecoins, Arbitrum and Polygon.
- **Release 3, Anvil controls** (done): fork any chain at any block, set balances, edit storage and
  code, mine and move the clock, save and load state, list the fork's transactions.
- **Release 4, Forge dashboard**: build, tests, gas reports, fuzz failures and coverage for a Foundry
  project.
- **Release 5, Chisel console**: a Solidity scratchpad next to the fork.

## License

[MIT](LICENSE). The app embeds the Geist and Martian Mono fonts, both under the
[SIL Open Font License 1.1](https://openfontlicense.org); their licence files ship in the `@fontsource-variable`
packages listed in `web/package.json`.
