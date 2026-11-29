import type {
  CallRequest,
  Chain,
  ContractInfo,
  ForkReply,
  NoteReply,
  ReadResult,
  SendReply,
  State,
  StepsReply,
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
  openLab: (token: string, pool?: string) => call<State>("POST", "/api/lab", { token, pool }),
  steps: (line: string) => call<StepsReply>("POST", "/api/steps", { line }),
  undo: () => call<NoteReply>("POST", "/api/undo", {}),
  reset: () => call<NoteReply>("POST", "/api/reset", {}),
  load: (req: { address: string; abi?: string; etherscan_key?: string }) =>
    call<ContractInfo>("POST", "/api/contract", req),
  read: (req: CallRequest) => call<ReadResult>("POST", "/api/contract/read", req),
  send: (req: CallRequest) => call<SendReply>("POST", "/api/contract/send", req),
};
