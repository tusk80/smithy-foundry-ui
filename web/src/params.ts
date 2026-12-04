import type { Param } from "./types";

/** Turns what was typed into a JSON argument: lists and tuples are parsed, the rest stays text. */
export function arg(p: Param, text: string): unknown {
  const t = text.trim();
  if (p.type.endsWith("]") || p.type.startsWith("(")) {
    try {
      return JSON.parse(t);
    } catch {
      return t;
    }
  }
  if (p.type === "bool") return t === "true" ? true : t === "false" ? false : t;
  return t;
}

export function placeholder(p: Param) {
  if (p.type.endsWith("]")) return `${p.type}: a list like [1, 2]`;
  if (p.type.startsWith("(")) return `${p.type}: a list like [a, b]`;
  if (p.type === "address") return "address (me = the caller)";
  if (p.type === "bool") return "true or false";
  if (p.type.startsWith("bytes")) return `${p.type}: 0x…`;
  return p.type;
}

/** One input of a raw ABI JSON, as the server's own Param: a tuple's type is "(uint256,address)". */
interface AbiInput {
  name?: string;
  type: string;
  components?: AbiInput[];
}

function param(i: AbiInput): Param {
  if (!i.type.startsWith("tuple")) return { name: i.name ?? "", type: i.type };
  const parts = (i.components ?? []).map(param);
  return { name: i.name ?? "", type: `(${parts.map((p) => p.type).join(",")})${i.type.slice(5)}`, components: parts };
}

/** A built contract's constructor: its inputs, and whether it takes coins. */
export function constructorOf(abi: unknown): { inputs: Param[]; payable: boolean } {
  const items = Array.isArray(abi) ? (abi as { type: string; inputs?: AbiInput[]; stateMutability?: string }[]) : [];
  const c = items.find((x) => x.type === "constructor");
  return { inputs: (c?.inputs ?? []).map(param), payable: c?.stateMutability === "payable" };
}
