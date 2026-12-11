# Changelog

## v0.4.3: Security updates

- Built with Go 1.27.5. The v0.4.2 binaries were built with Go 1.25.0, which has since had many security fixes in
  its TLS, HTTP and certificate code.
- go-ethereum 1.17.11 and OpenTelemetry 1.47.0 (GO-2026-6974). `govulncheck` finds nothing, and CI now runs it on
  every change and once a week.
- The web app builds with Vite 7.3.8 (four advisories against the dev server; the app you download was not affected).
- `smithy -version` shows the real version when installed with `go install`, instead of "dev".

## v0.4.2: Your own code, no window, no Foundry needed

- **From your code**, in the Contract tab: build a `.sol` file, a folder or a Foundry project with forge, then deploy a
  contract on the fork with its constructor's arguments, open a contract already there with your build's ABI, or put
  your code at an address while keeping its storage. Deployments show their events and changes and can be undone.
- No Foundry needed beforehand: when Smithy can't find `anvil`, its page offers to download Foundry's official release
  for the computer, checks it against Foundry's published SHA-256, and keeps only `anvil` in Smithy's cache folder.
- The Windows release runs in the background with no window: double-click `smithy.exe` and only the browser opens.
  If it can't start, a message box says why. Anvil runs without a window too.
- Starting Smithy while it already runs opens the page of the running one instead of failing.
- **Quit Smithy** at the bottom of the page stops Smithy and its fork, for when there is no terminal to press Ctrl+C in.

## v0.4.1: Starting on Windows

- Double-clicking `smithy.exe` no longer flashes a window that closes at once: if Smithy can't start, its window stays
  open with the reason and waits for Enter.
- Smithy finds `anvil` next to itself and in `~/.foundry/bin`, where `foundryup` puts it, not only on PATH; on Windows
  it explains how to get `anvil.exe`.

## v0.4.0: A new look

- A new look for the whole app. The trade lab leads with a verdict: Buy, Sell and Transfer in large type, each with a
  plain status under it, and a sentence that says what the steps add up to, like "Honeypot." when only selling fails.
  A sale that reverts strikes through "Sell" with one jolt, and amounts pop in as each step lands. Reduced motion keeps
  them still.
- Every step is one row: what was paid, sent or tried, a line through the pool, what arrived, and the tax, with ok or
  REVERTED and the reason shown under a failed step. Details, token transfers and the holding open from the row.
- The token's facts sit in one strip above the lab; its other pools open from there.
- Smithy is made by ChainK9, which checks tokens for traps automatically. A ChainK9 button sits in the header, and for
  a token on BNB Smart Chain, Ethereum or Base the trade lab and the contract panel link to its ChainK9 report.
- Close fork asks first. Light and dark themes follow the system, in Geist and Martian Mono.
- The trade lab lists a token's pools as a ranked list with depth bars, so thin pools look thin.
- The Fork tab's clock jumps by an hour, a day, a week or 30 days, or to a typed UTC time.
- Clearer storage reads, expandable fork-tool rows in the lab's timeline, and a compact header on phones.
- Fixed: an opened function in the contract panel shrank into a narrow box.

## v0.3.0: Anvil controls

- Fork any EVM chain from its RPC with **Other chain**: Smithy reads the chain ID, uses the preset when it has one, and
  otherwise names well-known chains. The contract panel and fork tools work on all of them.
- A Fork tab with tools that change the fork directly, each undoable:
  - set any address's coin or ERC-20 balance; for tokens Smithy finds and shows the storage slot `balanceOf` reads;
  - read and write storage slots, with a helper for mapping entries;
  - replace a contract's code with another's or with pasted bytecode;
  - mine blocks and jump the clock to a later date;
  - save the fork's state to a file in Anvil's format, and load one back;
  - list every transaction mined on the fork, with addresses and functions named.
- Fork tests check each tool on real BSC tokens and fixtures, that a saved state loads back to the same balances, and
  that a storage edit shows in the contract panel.

## v0.2.0: V3 pools and more chains

- The trade lab finds every pool of a token: V2 pairs and V3 pools in each fee tier, against the wrapped coin, USDT or USDC.
- It trades in the deepest pool and lists the others, deepest first; switch pools from the token card or with `-pool`.
- Uniswap V3 and PancakeSwap V3: quotes from QuoterV2, trades through SwapRouter02 and the PancakeSwap Smart Router.
- Tokens paired with a stablecoin trade through the stablecoin's pool with the wrapped coin.
- A V3 pool refusing a taxed sale ("IIA") is explained, with a pointer to the token's V2 pool.
- Arbitrum One (SushiSwap V2, Uniswap V3) and Polygon (QuickSwap V2, Uniswap V3).
- Live tests check every preset address on its chain and simulate a buy and sale in each kind of pool.
- Fork tests trade fixture tokens in PancakeSwap V3 pools and through USDT, check which pool the lab picks, and
  see a taxed sale refused by a V3 pool.

Also in this release:

- Terminal mode: Ctrl+C at the step prompt now quits at once and stops Anvil, instead of waiting for Enter.
- Smithy checks `anvil --version` at start, shows it, and warns when Anvil is older than Foundry 1.x.
- A fork test checks that undo puts back the wallet's coin and tokens, the pool's reserves and the clock
  exactly, and that reset returns the fork to its first block.

## v0.1.0: Trade lab and contract panel

Trade lab:

- Fork BNB Smart Chain, Ethereum or Base with your own Anvil, from a public RPC or your own.
- Open any token with a Uniswap V2-style pool against the wrapped coin (PancakeSwap V2, Uniswap V2).
- Run steps in a small language: buy, sell a share or an amount, transfer, wait, call as the owner or any address, undo, reset.
- Each step shows what was paid and received, the pool's own quote, the effective tax, gas, every token transfer, and for a revert the contract that refused and its reason.

Contract panel:

- Load any contract on the fork and call its functions from a form.
- ABI from Sourcify, from Etherscan with your key, or pasted (plain ABI or Foundry artifact).
- Proxies followed to their implementation: EIP-1967, beacon, EIP-1822, the older OpenZeppelin slot, EIP-1167 clones, Safe.
- Unverified contracts: selectors read from the bytecode and named from the Sourcify signature database, 4byte.directory or a built-in list; unnamed selectors can be called by typing a signature.
- Read and simulate with `eth_call`; send on the fork as the test wallet, the lab wallet, the owner or any address.
- Each sent call shows the return value, the call tree with the failing frame, decoded events, token and coin balance changes, and storage writes.
- Reverts decoded everywhere: `require` messages, panic codes with their meaning, custom errors with arguments.

Both:

- One undo history across the two panels, backed by Anvil snapshots.
- Web app on 127.0.0.1 and a terminal mode for scripts.
