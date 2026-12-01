import { useState, type FormEvent } from "react";
import type { Chain } from "./types";
import { Glyph, Spinner } from "./bits";
import { APP } from "./name";

// Addresses anyone can try: tokens with deep, plain pools.
const examples: Record<string, { label: string; token: string }[]> = {
  bsc: [{ label: "CAKE", token: "0x0E09FaBB73Bd3Ade0a17ECC321fD13a19e81cE82" }],
  eth: [
    { label: "PEPE", token: "0x6982508145454Ce325dDbE47a25d4ec3d2311933" },
    { label: "UNI", token: "0x1f9840a85d5aF5bf1D1762F925BDADdC4201F984" },
  ],
  base: [{ label: "cbBTC", token: "0xcbB7C0000aB88B473b1f5aFd9ef808440eed33Bf" }],
  arb: [{ label: "ARB", token: "0x912CE59144191C1204E64559FE8253a0e49E6548" }],
  pol: [{ label: "LINK", token: "0x53E0bca35eC356BD5ddDFebbD1Fc0fD03FaBad39" }],
};

/** The chain key for "any chain from my RPC". */
const CUSTOM = "custom";

interface Props {
  chains: Chain[];
  busy: boolean;
  error?: string;
  onOpen: (req: { chain: string; address?: string; rpc?: string; block?: number }) => void;
}

export function OpenForm({ chains, busy, error, onOpen }: Props) {
  const [chain, setChain] = useState("bsc");
  const [token, setToken] = useState("");
  const [rpc, setRpc] = useState("");
  const [block, setBlock] = useState("");
  const [advanced, setAdvanced] = useState(false);
  const custom = chain === CUSTOM;
  const current = chains.find((c) => c.key === chain);
  const valid = (token.trim() === "" || /^0x[0-9a-fA-F]{40}$/.test(token.trim())) && (!custom || rpc.trim() !== "");

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!valid || busy) return;
    const b = parseInt(block, 10);
    onOpen({ chain, address: token.trim() || undefined, rpc: rpc.trim() || undefined, block: b > 0 ? b : undefined });
  };

  return (
    <form className="start" onSubmit={submit}>
      <h1>Start a fork</h1>
      <p className="lead">
        {APP} forks the chain into a local Anvil node. Trade a token step by step, or call any function of any contract
        as any address. Every change is real on the fork, can be undone, and never reaches the chain.
      </p>

      <div className="field">
        <span className="k">Chain</span>
        <div className="chips chains" role="radiogroup" aria-label="Chain">
          {chains.map((c) => (
            <button
              type="button"
              key={c.key}
              role="radio"
              aria-checked={chain === c.key}
              className="chip"
              onClick={() => setChain(c.key)}
            >
              {c.name}
            </button>
          ))}
          <button type="button" role="radio" aria-checked={custom} className="chip" onClick={() => setChain(CUSTOM)}>
            Other chain
          </button>
        </div>
      </div>

      {custom && (
        <label className="field">
          <span className="k">RPC URL of the chain</span>
          <input
            className="input mono"
            value={rpc}
            onChange={(e) => setRpc(e.target.value)}
            placeholder="https://…"
            spellCheck={false}
            autoComplete="off"
          />
          <span className="hint">
            Any EVM chain Anvil can fork. {APP} reads its chain ID. The contract panel and the fork tools work on any
            chain; the trade lab needs one of the chains above. The URL stays on this machine.
          </span>
        </label>
      )}

      <label className="field">
        <span className="k">Token or contract (optional)</span>
        <input
          className="input mono"
          value={token}
          onChange={(e) => setToken(e.target.value)}
          placeholder="0x…"
          spellCheck={false}
          autoComplete="off"
        />
      </label>
      {!custom && examples[chain] && (
        <div className="examples">
          Try{" "}
          {examples[chain].map((x) => (
            <button type="button" className="chip mono" key={x.token} onClick={() => setToken(x.token)}>
              {x.label}
            </button>
          ))}
        </div>
      )}

      <button
        type="button"
        className="linkbtn disclose"
        onClick={() => setAdvanced(!advanced)}
        aria-expanded={advanced}
      >
        {custom ? "Fork block" : "Your RPC and the fork block"}
        <Glyph name="chev" />
      </button>
      {advanced && (
        <div className="advanced">
          {!custom && (
            <label className="field">
              <span className="k">Your RPC URL (optional)</span>
              <input
                className="input mono"
                value={rpc}
                onChange={(e) => setRpc(e.target.value)}
                placeholder={current ? `default: ${current.rpc}` : ""}
                spellCheck={false}
                autoComplete="off"
              />
              <span className="hint">
                Stays on this machine and is never shown in full. Public RPCs can be slow or rate limited.
              </span>
            </label>
          )}
          <label className="field">
            <span className="k">Fork block (optional)</span>
            <input
              className="input mono"
              value={block}
              onChange={(e) => setBlock(e.target.value.replace(/\D/g, ""))}
              placeholder="latest"
              inputMode="numeric"
            />
            <span className="hint">An older block needs an archive RPC.</span>
          </label>
        </div>
      )}

      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}

      <button type="submit" className="run run--wide" disabled={!valid || busy}>
        {busy ? (
          <>
            <Spinner /> Forking {current?.name ?? "the chain"}…
          </>
        ) : (
          <>
            Start the fork
            <Glyph name="enter" />
          </>
        )}
      </button>
      {busy && <p className="hint">The first fork fetches the token's state from the RPC, usually 5 to 30 seconds.</p>}
    </form>
  );
}
