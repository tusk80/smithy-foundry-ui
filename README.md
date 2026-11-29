# Smithy

**Handle hot contracts without getting burned.**

Smithy is a local workbench for smart contracts, built on [Foundry](https://getfoundry.sh). It starts
your own [Anvil](https://book.getfoundry.sh/anvil/) fork of an EVM chain and gives you two panels on it:

- **Trade lab**: trade a token step by step. Buy, sell part of it, wait a day, flip a switch as the
  owner, sell again. After every step you see what you paid, what arrived, the tax the token took,
  every token transfer, and when something reverts, which contract refused and why.
- **Contract panel**: paste any contract address. Smithy finds its ABI (or reads the functions out of
  the bytecode when it is unverified), follows proxies to their implementation, and gives you a form
  for every function. Call it as your test wallet, the owner, or any address, and see what it returned,
  the call tree, events, token and coin balance changes, and every storage slot it wrote.

Both panels share one history, and any step or call can be undone. Nothing leaves your machine: every
transaction runs on the local fork, so you can see what a contract does before anyone risks money on it.

![Smithy on a live BSC honeypot: the buy works, the sell reverts, and the contract panel shows where tokens sent to the pool really go](docs/demo.gif)

> Release 2 of a bigger plan: one app for the whole Foundry toolkit (Anvil, Cast, Forge, Chisel).
> See the [roadmap](#roadmap).

## Quick start

You need [Foundry](https://getfoundry.sh) 1.x (for `anvil`; Smithy checks `anvil --version` at start and
warns on an older one) and Go 1.25 or newer.

```sh
go install github.com/tusk80/smithy-foundry-ui/cmd/smithy@latest
smithy
```

Smithy opens `http://127.0.0.1:8420` in your browser. Pick a chain, paste a token or contract address,
and press **Start the fork**. A token with a pool opens in the trade lab; anything else opens in the
contract panel. A ready-made binary for Windows, macOS and Linux is on the
[releases page](https://github.com/tusk80/smithy-foundry-ui/releases) if you'd rather not install Go.

By default Smithy forks from a public RPC. For speed, or to fork an older block, paste your own RPC URL
under **RPC and block**. It stays on your machine and is never shown in full.

## The contract panel

Paste an address and press **Load**. Smithy works out what the contract is:

- **The ABI** comes from [Sourcify](https://sourcify.dev) first, then from Etherscan if you give it an
  API key (any Etherscan V2 key covers every chain), or from an ABI you paste (a plain ABI or a Foundry
  artifact).
- **Proxies** are followed: EIP-1967 (transparent and UUPS), beacon proxies, EIP-1822, the older
  OpenZeppelin slot, EIP-1167 clones and Safe wallets. The implementation's functions are listed,
  and the proxy's own functions are marked.
- **Unverified code** still gets a list: Smithy reads the function selectors out of the bytecode and
  names them from the [Sourcify signature database](https://docs.sourcify.dev/docs/api/#signature-database)
  (or 4byte.directory), plus a built-in list of the usual token, ownership and proxy functions.
  Guessed names are marked. A selector nothing can name shows as "unnamed"; type a signature for it
  and Smithy checks that the selector matches before calling.

Functions are grouped into **Read** (view and pure), **Write**, and **Not sure** (guessed names, where
the bytecode does not say whether a function writes). For each one:

- **Read** or **Simulate** runs an `eth_call`: you see the decoded answer or the revert reason, and the
  fork does not change.
- **Send on the fork** sends a real transaction on the fork as the caller you picked, impersonated, so
  no key is needed. You see what it returned, the call tree with every contract it touched and where it
  reverted, decoded events, token balance changes, coin balance changes, and storage writes.
- Arguments: numbers as text (a `×10^18` button turns whole tokens into raw units on a token), `me` for
  the caller's address, lists and tuples as JSON (`[1, 2]`, `["0x…", 3000, true]`).
- **Raw calldata** sends any bytes, for calls the list does not cover.

Reverts are decoded whatever the source: `require` messages, panic codes with their meaning
("division or modulo by zero"), and custom errors with their arguments, named from the ABI or the
signature database.

The caller can be the **test wallet** (given 1000 of the chain's coin), the **lab wallet** (the trade
lab's wallet, with what it bought), the contract's **owner**, or **any address**.

## The trade lab

Type steps in the bar, or click the chips. Several steps can go on one line, separated by commas.

| Step | What it does |
| --- | --- |
| `buy 0.1` | Spend 0.1 of the chain's coin (BNB or ETH) on the token through the DEX router |
| `sell 40%` · `sell all` · `sell 1000 tokens` | Sell a share of what you hold, or an exact amount |
| `transfer 10%` | Send tokens to a fresh wallet and measure what arrives (a wallet-to-wallet tax) |
| `wait 1d` · `wait 30m` · `wait 2w` | Move the fork's clock forward and mine blocks along the way |
| `as owner call setSellFee(uint256) 99` | Call any function as the token's owner, by impersonation |
| `as 0xAddr call pause()` | Call as any address |
| `undo` · `reset` | Take back the last step, or go back to the fork's first block |
| `status` | Show what you hold and what it is worth now |

In a call, `me` stands for your test wallet: `as owner call excludeFromFee(address,bool) me true`.

What each step reports:

- **Paid and received**, next to the **pool's own quote** for the same trade (the router's
  `getAmountsOut`, which already includes the pool's swap fee).
- **Tax**: the share of the quote that did not arrive. A 0.00% tax means the token took nothing.
- **Token transfers** in the transaction, with known addresses named, so you see where a tax went.
- **Revert**: the contract in the call tree that failed first, and its reason (a `require`
  message, a panic code or a custom error).
- Gas, the transaction hash on the fork, the fork's clock, and what your tokens are worth now.

## Example: a live honeypot

On 28 November 2026 a new BSC token called BNBunnies had about 8 WBNB in its PancakeSwap pool and
ownership renounced to the zero address. Its pool was growing as people bought in. Here is what
Smithy found in a few seconds, in terminal mode:

```text
$ smithy -chain bsc 0xFB2cDc96A9540511376faaEeDa27CF3813c809b2 buy 0.1, sell 40%, transfer 10%
token   BNBunnies (BNBunnies) 0xFB2cDc96A9540511376faaEeDa27CF3813c809b2 on BNB Smart Chain
pair    0x8237cDc98884fBfe0325359a60bDdf7aC761022C on PancakeSwap V2, holding 601334486349.709854 BNBunnies and 8.481785 WBNB
owner   0x0000000000000000000000000000000000000000
fork    block 136316406, trading as 0xDFd85C4C41fBA170A2466A079F0880d1c2A23340

  buy 0.1              ok       0.1 BNB -> 6989777658.975032 BNBunnies, tax 0.00%
  sell 40%             REVERTED
                                in the router: "PancakeLibrary: INSUFFICIENT_INPUT_AMOUNT"
                                the pool received none of the tokens sold: the token kept or redirected them (a 100% sell tax or a blocked transfer)
  transfer 10%         ok       698978830.685503 BNBunnies -> 698978830.685503 BNBunnies, tax 0.00%
```

Buying works and costs nothing extra. Sending tokens to another wallet works too. But on every sale
the pool never receives the tokens, so the router refuses to pay out: the token blocks transfers to
its own pool, whoever owns it. Renouncing ownership did not make it safe.

The contract panel shows how. Loaded there, the token turns out to be an EIP-1967 proxy, so its code
can still be replaced even though `owner()` returns the zero address. Sending 1,000 tokens to the pool
as the lab wallet goes through, but the balance changes tell a different story from the events: the
token logs a `Transfer` of 0 to the pool, and the 1,000 tokens land in an unrelated wallet,
`0x09828E8c9Eef23850b0bF618CBDE5E40c0D0DfB1` (block 136353460, 29 November 2026, when the pool held
about 16 WBNB).

Fresh tokens change fast, so the same address may behave differently by the time you read this. To
replay this exact moment, fork at the block above with an archive RPC (`-block 136316406 -rpc …`).

## Terminal mode

Give a token address and Smithy runs in the terminal instead of the browser. With steps after the
address it runs them and exits; without, it gives you a prompt.

```sh
smithy -chain bsc 0xToken buy 0.1, sell 40%, wait 1d, sell all
smithy -chain base -rpc https://your-node 0xToken
```

| Flag | Default | Meaning |
| --- | --- | --- |
| `-chain` | `bsc` | `bsc`, `eth` or `base` |
| `-rpc` | a public RPC | RPC to fork from (also `SMITHY_RPC`) |
| `-block` | latest | Fork at this block (needs an archive RPC) |
| `-addr` | `127.0.0.1:8420` | Where the web app listens; Smithy refuses anything but localhost |
| `-anvil-bin` | `anvil` | Path to the Anvil binary |
| `-no-open` | off | Do not open the browser |

`SMITHY_ETHERSCAN_KEY` gives the contract panel an Etherscan key without typing it in the page.

## How it works

```text
 browser (React)  ── JSON over HTTP, 127.0.0.1 only ──>  smithy (one Go binary)
                                                           │  JSON-RPC: snapshots, impersonation,
                                                           │  time travel, debug_traceTransaction
                                                           v
                                                         anvil --fork-url <your RPC>   (child process)
                                                           │  read only: state is fetched on demand
                                                           v
                                                         the real chain
```

- **One binary.** The React app is built into the Go binary with `go:embed`, so there is nothing else
  to run. Smithy starts Anvil as a child process and stops it when you close Smithy or the fork.
- **Trades** go through the chain's Uniswap V2-style router with the fee-on-transfer swap functions,
  so a taxed token's trade succeeds and the tax shows up as a shortfall against the quote.
- **The wallet** is a fresh address funded with `anvil_setBalance` and driven with
  `anvil_impersonateAccount`. There are no private keys anywhere in Smithy.
- **Undo** is an `evm_snapshot` before every step and an `evm_revert` to take it back.
- **Wait** is `anvil_mine` with an interval, so both the clock and the block number move.
- **Reverts** are read from Anvil's `debug_traceTransaction` call tree: Smithy follows the failed calls
  down to the first contract that refused and decodes what it returned.
- **Contract calls** are sent from an impersonated caller. The call tree comes from the `callTracer`,
  the storage writes and coin balance changes from the `prestateTracer` in diff mode, and token balance
  changes from the `Transfer` events.
- **One history**: Anvil drops every later snapshot when it reverts to an earlier one, so the trade lab
  and the contract panel share one undo stack rather than keeping their own.

### Safety

- Smithy only ever writes to its own local fork. It never signs or sends a transaction to a real chain.
- The server listens on 127.0.0.1 and refuses requests whose `Host` or `Origin` is not localhost, so
  other websites cannot drive it through your browser (DNS rebinding or cross-site posts).
- Your RPC URL is kept out of the page and out of error messages: it is replaced by `<rpc>` or cut
  to its host. An Etherscan key is kept in your browser's local storage, sent only to Smithy, and
  scrubbed from every answer.
- The only outside calls are to your RPC (through Anvil), Sourcify, the signature databases and, with a
  key, Etherscan. They receive contract addresses and selectors, nothing else.

## Limits

- The trade lab needs a Uniswap V2-style pool against the wrapped coin: PancakeSwap V2 on BSC, Uniswap
  V2 on Ethereum and Base. V3 pools come in release 1.1.
- One fork at a time, on BNB Smart Chain, Ethereum or Base. Any chain comes with release 3.
- A function guessed from the bytecode has no known return types (except the usual token and ownership
  functions), so its answer shows as raw hex.
- Public RPCs can be slow or rate limited. If opening fails, paste your own RPC.

## Development

```sh
# the Go side
gofmt -l . && go vet ./... && go test ./...

# fork tests: deploy the fixtures on a BSC fork, trade them and call them (needs anvil and forge)
SMITHY_FORK_RPC=https://bsc-rpc.publicnode.com go test ./internal/workspace/ -v

# the web app, with hot reload (run `go run ./cmd/smithy -no-open` alongside it)
cd web && npm ci && npm run dev

# rebuild the embedded app after changing web/
cd web && npm run build
```

The fixture tokens in [`testdata/fixtures`](testdata/fixtures) are small Solidity contracts made for the
tests: a clean token, a 5%/10% tax token, a honeypot that blocks sales, a token whose owner can
switch on a 100% sell fee, a vault with tuples and custom errors, and a proxy in front of it. The fork
tests check that Smithy reports exactly what each one is built to do.

| Path | What |
| --- | --- |
| `cmd/smithy` | Flags, the web server, terminal mode |
| `internal/anvil` | Start or attach Anvil, impersonated sends, snapshots, time travel |
| `internal/chains` | Chain presets: router, factory, wrapped coin, public RPCs, explorer |
| `internal/dex` | Find the pool, quote, buy and sell through a V2 router |
| `internal/steps` | The step language parser |
| `internal/lab` | The trade lab: runs steps on a token, measures tax |
| `internal/contract` | The contract panel: ABI sources, proxies, selectors, calls, traces, state changes |
| `internal/workspace` | One fork: the lab, the contract book and the shared undo history |
| `internal/forktest` | Test helpers: fork BSC, build and deploy the fixtures |
| `internal/evm` | ABI calls, calldata from a signature, revert reasons, token transfers |
| `internal/server` | The local JSON API and the embedded web app |
| `web/` | The React + Vite + TypeScript app |

## Roadmap

Each release is finished and usable before the next starts.

- **Release 1, trade lab**: fork, trade, see tax and reverts, undo.
- **Release 2, contract panel** (Cast), this one: any contract's ABI from Sourcify or Etherscan, proxies
  followed, selectors named for unverified code, a form for every function, calls as anyone, decoded
  traces, events and storage changes.
- **Release 1.1, more pools**: Uniswap and PancakeSwap V3, multi-hop routes, more chains.
- **Release 3, Anvil controls**: fork any chain at any block, set balances, edit storage and code, save
  and load state.
- **Release 4, Forge dashboard**: build, tests, gas reports, fuzz failures and coverage for a Foundry project.
- **Release 5, Chisel console**: a Solidity scratchpad next to the fork.

## License

[MIT](LICENSE)
