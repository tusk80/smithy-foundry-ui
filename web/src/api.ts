import type {
  Blocks,
  CallRequest,
  Chain,
  ChangeReply,
  ContractInfo,
  ForkReply,
  NoteReply,
  ReadResult,
  Setup,
  BuildReply,
  SendReply,
  State,
  StepsReply,
  Word,
} from "./types";

async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(path, {
    method,
    headers: body === undefined ? undefined : { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch {
    throw new Error(text || `HTTP ${res.status}`);
  }
  if (!res.ok) {
    const msg = (data as { error?: string } | null)?.error;
    throw new Error(msg || `HTTP ${res.status}`);
  }
  return data as T;
}

export const api = {
  chains: () => call<Chain[]>("GET", "/api/chains"),
  state: () => call<State | null>("GET", "/api/state"), // null when no fork is open
  openFork: (req: { chain: string; address?: string; rpc?: string; block?: number }) =>
    call<ForkReply>("POST", "/api/fork", req),
  closeFork: () => call<void>("DELETE", "/api/fork"),
  setup: () => call<Setup>("GET", "/api/setup"),
  /** Starts downloading anvil; follow it with setup(). */
  startSetup: () => call<Setup>("POST", "/api/setup", {}),
  /** Stops Smithy itself, with its fork. */
  quit: () => call<void>("POST", "/api/quit", {}),
  openLab: (token: string, pool?: string) => call<State>("POST", "/api/lab", { token, pool }),
  steps: (line: string) => call<StepsReply>("POST", "/api/steps", { line }),
  undo: () => call<NoteReply>("POST", "/api/undo", {}),
  reset: () => call<NoteReply>("POST", "/api/reset", {}),
  load: (req: { address: string; abi?: string; etherscan_key?: string }) =>
    call<ContractInfo>("POST", "/api/contract", req),
  read: (req: CallRequest) => call<ReadResult>("POST", "/api/contract/read", req),
  send: (req: CallRequest) => call<SendReply>("POST", "/api/contract/send", req),

  // the user's own code
  build: (req: { path?: string; name?: string; source?: string }) => call<BuildReply>("POST", "/api/local/build", req),
  deploy: (req: { id: number; args: unknown[]; from: string; value?: string }) =>
    call<SendReply>("POST", "/api/local/deploy", req),
  attach: (req: { id: number; address: string }) => call<ContractInfo>("POST", "/api/local/attach", req),
  putCode: (req: { id: number; address: string }) => call<ChangeReply>("POST", "/api/local/code", req),

  // fork tools
  setBalance: (req: { address: string; token?: string; amount: string }) =>
    call<ChangeReply>("POST", "/api/tools/balance", req),
  readSlot: (req: { address: string; slot: string; key?: string }) => call<Word>("POST", "/api/tools/storage", req),
  writeSlot: (req: { address: string; slot: string; key?: string; value: string }) =>
    call<ChangeReply>("POST", "/api/tools/storage/write", req),
  setCode: (req: { address: string; from?: string; code?: string }) =>
    call<ChangeReply>("POST", "/api/tools/code", req),
  mine: (blocks: number, interval: number) => call<ChangeReply>("POST", "/api/tools/mine", { blocks, interval }),
  setTime: (time: number) => call<ChangeReply>("POST", "/api/tools/time", { time }),
  blocks: () => call<Blocks>("GET", "/api/tools/blocks"),
  /** The fork's state as a file to save, with the name the server gives it. */
  saveState: async (): Promise<{ blob: Blob; name: string }> => {
    const res = await fetch("/api/tools/state");
    if (!res.ok) {
      const data = await res.json().catch(() => null);
      throw new Error((data as { error?: string } | null)?.error || `HTTP ${res.status}`);
    }
    const name = /filename="([^"]+)"/.exec(res.headers.get("Content-Disposition") ?? "")?.[1] ?? "smithy-state.json";
    return { blob: await res.blob(), name };
  },
  /** Loads a state file over the fork; the file itself is the request body. */
  loadState: async (file: File): Promise<ChangeReply> => {
    const res = await fetch(`/api/tools/state?name=${encodeURIComponent(file.name)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: file,
    });
    const data = await res.json().catch(() => null);
    if (!res.ok) throw new Error((data as { error?: string } | null)?.error || `HTTP ${res.status}`);
    return data as ChangeReply;
  },
};
