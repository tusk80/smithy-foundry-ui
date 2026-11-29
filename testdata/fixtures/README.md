# Test fixtures

Small tokens that Smithy's fork tests deploy onto a local Anvil fork of BNB Smart Chain, give a
PancakeSwap V2 or V3 pool, and trade through the lab. They are test fixtures only.

| Token | What it does | What the lab must show |
| --- | --- | --- |
| `CleanToken` | Nothing unusual | Buy and sell with 0% tax |
| `TaxToken` | 5% of buys, 10% of sells go to a tax wallet | Buy tax 5%, sell tax 10%, a transfer to `0x…Fee5` |
| `HoneypotToken` | Only the owner can sell | Buy works, sell reverts in the token with its reason |
| `FeeSwitchToken` | Owner can raise the sell fee to 100% | Sells work until the owner call, then revert |
| `Vault` | Not a token: a contract with a tuple config, payable deposits, owner-only calls and custom errors | The contract panel reads and decodes the tuple, shows `NotOwner()` and `TooMuch(5, 0)` with their arguments, and undo takes a call back |
| `FixtureProxy` | An EIP-1967 proxy in front of `Vault` | The panel finds the implementation and calls through the proxy; unverified, its functions come from the bytecode |
