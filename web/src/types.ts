// Shapes of the Go API's JSON (internal/server, internal/lab).

export interface Dex {
  name: string;
  kind: "v2" | "v3";
  router: string;
  factory: string;
  quoter?: string;
  fees?: number[];
}

export interface Coin {
  symbol: string;
  address: string;
  decimals: number;
}

export interface Chain {
  key: string;
  id: number;
  name: string;
  native: string;
  wrapped: string;
  dexes: Dex[] | null; // null on a chain Smithy has no preset for
  stables: Coin[] | null;
  explorer: string; // "" when unknown
  rpc?: string; // the public RPC used by default; presets only
}

/** One pool a token trades in. Depth is what it holds of the coin it pairs the token with, in the native coin. */
export interface PoolInfo {
  address: string;
  dex: string;
  fee?: string;
  paired: string;
  depth: string;
}

export interface Info {
  chain_id: number;
  chain_key: string;
  explorer: string;
  chain: string;
  native: string;
  token: string;
  name?: string;
  symbol?: string;
  decimals: number;
  total_supply?: string;
  owner?: string;
  dex: string;
  pool: string;
  fee?: string;
  paired: string;
  via?: string;
  pool_token?: string;
  pool_paired?: string;
  pools: PoolInfo[] | null;
  block: number;
  wallet: string;
}

export interface Move {
  from: string;
  to: string;
  from_addr: string;
  to_addr: string;
  amount: string;
}

export interface Result {
  step: string;
  symbol?: string;
  kind: string;
  ok: boolean;
  reverted?: boolean;
  error?: string;
  why?: string;
  paid?: string;
  got?: string;
  expected?: string;
  tax_pct?: number;
  gas?: number;
  tx?: string;
  moves?: Move[];
  held: string;
  worth?: string;
  clock: string;
  note?: string;
}

/** Whether Smithy has Foundry's anvil, and how downloading it is going. */
export interface Setup {
  needed: boolean;
  forge_needed: boolean; // building the user's code needs forge
  status: "" | "downloading" | "failed";
  done: number;
  total: number;
  error?: string;
  version: string; // the Foundry release offered
  archive: string; // its file name; "" when Foundry has none for this machine
  dir: string; // where anvil is kept
  platform: string; // "windows/amd64"
}

export interface Fork {
  chain: Chain;
  block: number;
  rpc: string;
  caller: string;
}

/** What a fork tool did: a line for the history and its details. */
export interface Change {
  label: string;
  lines?: string[];
}

export interface Entry {
  kind: "lab" | "call" | "fork";
  lab?: Result;
  call?: TxResult;
  fork?: Change;
}

export interface State {
  fork: Fork;
  lab: Info | null;
  history: Entry[];
}

export interface ForkReply extends State {
  opened: "lab" | "contract" | "";
  note?: string;
}

export interface StepsReply extends State {
  results: Result[];
  error?: string;
}

export interface NoteReply extends State {
  note: string;
}

export interface Param {
  name: string;
  type: string;
  components?: Param[];
}

export interface Fn {
  selector: string;
  name: string;
  signature: string;
  inputs: Param[];
  outputs: Param[];
  mutability: "view" | "pure" | "nonpayable" | "payable" | "unknown";
  guessed: boolean;
  proxy: boolean;
}

export interface Proxy {
  kind: string;
  implementation: string;
  beacon?: string;
  admin?: string;
}

export interface ContractInfo {
  address: string;
  name: string;
  code_size: number;
  balance: string;
  source: string;
  notes: string[] | null;
  proxy?: Proxy;
  owner?: string;
  token?: { name: string; symbol: string; decimals: number };
  functions: Fn[];
  unnamed: number;
}

export interface Value {
  name?: string;
  type: string;
  value: string | boolean | Value[];
}

export interface CallRequest {
  address: string;
  selector: string;
  signature?: string;
  args: unknown[];
  data?: string;
  from: string;
  value?: string;
}

export interface ReadResult {
  ok: boolean;
  outputs?: Value[];
  raw?: string;
  reason?: string;
  error?: string;
}

export interface Frame {
  type: string;
  from: string;
  to: string;
  to_name?: string;
  value?: string;
  function: string;
  guessed?: boolean;
  args?: Value[];
  outputs?: Value[];
  error?: string;
  reason?: string;
  gas: number;
  calls?: Frame[];
}

export interface TxEvent {
  address: string;
  address_name?: string;
  name: string;
  signature?: string;
  args?: Value[];
  topics?: string[];
  data?: string;
}

export interface TxResult {
  label: string;
  to: string;
  to_name?: string;
  from: string;
  from_name?: string;
  value?: string;
  ok: boolean;
  reverted?: boolean;
  reason?: string;
  error?: string;
  gas?: number;
  tx?: string;
  outputs?: Value[];
  events: TxEvent[];
  trace?: Frame;
  tokens: { token: string; symbol?: string; holder: string; name?: string; delta: string; raw_unit?: boolean }[];
  coins: { address: string; name?: string; before: string; after: string; delta: string }[];
  storage: { address: string; name?: string; slot: string; before: string; after: string }[];
  notes?: string[];
}

/** One contract of a build of the user's code. */
export interface BuiltContract {
  id: number;
  name: string;
  file: string;
  abi: unknown;
}

export interface BuildReply {
  root?: string;
  project: boolean; // root is a Foundry project
  contracts: BuiltContract[];
  skipped?: string[];
}

export interface SendReply extends State {
  result: TxResult;
}

export interface ChangeReply extends State {
  change: Change;
}

/** One storage slot's value, read three ways. */
export interface Word {
  address: string;
  slot: string;
  value: string;
  number: string;
  as_address?: string;
}

export interface TxInfo {
  hash: string;
  from: string;
  from_name?: string;
  to?: string;
  to_name?: string;
  created?: string;
  function?: string;
  selector?: string;
  value?: string;
  ok: boolean;
  gas: number;
}

export interface BlockInfo {
  number: number;
  time: string;
  txs: TxInfo[];
}

export interface Blocks {
  start: number;
  head: number;
  clock: string;
  blocks: BlockInfo[];
  scanned: number;
  more: boolean;
}
