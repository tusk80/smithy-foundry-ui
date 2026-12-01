import { useEffect, useState, type FormEvent } from "react";
import { api } from "./api";
import type { Chain, Result, State } from "./types";
import { Logo, Spinner } from "./bits";
import { APP } from "./name";
import { OpenForm } from "./OpenForm";
import { Lab } from "./Lab";
import { ContractPanel } from "./ContractPanel";
import { ForkTools } from "./ForkTools";

type Tab = "lab" | "contract" | "tools";

export function App() {
  const [chains, setChains] = useState<Chain[]>([]);
  const [state, setState] = useState<State | null>(null);
  const [tab, setTab] = useState<Tab>("lab");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const [notes, setNotes] = useState<Result[]>([]);
  const [contractAddr, setContractAddr] = useState<string>();
  // Bumped on close so the contract panel starts empty on the next fork.
  const [forkId, setForkId] = useState(0);
  // Bumped on every change to the fork, so the fork tools' block list re-reads.
  const [version, setVersion] = useState(0);
  const update = (s: State) => {
    setState(s);
    setVersion((v) => v + 1);
  };

  useEffect(() => {
    api.chains().then(setChains, (e) => setError(String(e.message ?? e)));
    api.state().then(setState, (e) => setError(e.message));
  }, []);

  const guard = async (fn: () => Promise<void>) => {
    setBusy(true);
    setError(undefined);
    try {
      await fn();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const open = (req: { chain: string; address?: string; rpc?: string; block?: number }) =>
    guard(async () => {
      setNotes([]);
      const out = await api.openFork(req);
      update(out);
      setForkId((n) => n + 1);
      if (out.opened === "contract") {
        setContractAddr(req.address);
        setTab("contract");
      } else {
        setContractAddr(undefined);
        setTab("lab");
      }
      if (out.note) setNotes([{ step: "open", kind: "note", ok: true, note: out.note, held: "", clock: "" }]);
    });

  const openLab = (token: string, pool?: string) =>
    guard(async () => {
      setNotes([]);
      update(await api.openLab(token, pool));
    });

  const run = (line: string) =>
    guard(async () => {
      const out = await api.steps(line);
      update(out);
      // Undo, reset and status leave no card in the history; show what they said instead.
      setNotes(out.results.filter((r) => r.kind === "undo" || r.kind === "reset" || r.kind === "status"));
      if (out.error) setError(out.error);
    });

  const rewind = (which: "undo" | "reset") =>
    guard(async () => {
      const out = which === "undo" ? await api.undo() : await api.reset();
      update(out);
      setNotes([{ step: which, kind: which, ok: true, note: out.note, held: "", clock: "" }]);
    });

  const close = async () => {
    setBusy(true);
    try {
      await api.closeFork();
    } finally {
      setState(null);
      setNotes([]);
      setError(undefined);
      setContractAddr(undefined);
      setBusy(false);
    }
  };

  const fork = state?.fork;
  return (
    <>
      <header className="top">
        <div className="brand">
          <Logo />
          <span className="name">{APP}</span>
          <span className="tag">Foundry lab</span>
        </div>
        {fork && (
          <div className="fork">
            <span className="fork-status">
              <span className="dot" aria-hidden="true" />
              <span>
                {fork.chain.name} fork · block {fork.block.toLocaleString()}
              </span>
            </span>
            <span className="fork-actions">
              <button
                type="button"
                className="ghost"
                onClick={() => rewind("undo")}
                disabled={busy || state.history.length === 0}
                title="Take back the last step, call or fork tool"
              >
                Undo
              </button>
              <button
                type="button"
                className="ghost"
                onClick={() => rewind("reset")}
                disabled={busy || state.history.length === 0}
                title="Go back to the fork's first block"
              >
                Reset
              </button>
              <button type="button" className="ghost" onClick={close} disabled={busy} title="Stop the fork's Anvil">
                Close<span className="wide-only"> fork</span>
              </button>
            </span>
          </div>
        )}
      </header>
      <main>
        {state && fork ? (
          <>
            <nav className="tabs" role="tablist" aria-label="Panels">
              <button
                type="button"
                role="tab"
                aria-selected={tab === "lab"}
                className={tab === "lab" ? "on" : ""}
                onClick={() => setTab("lab")}
              >
                Trade lab
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === "contract"}
                className={tab === "contract" ? "on" : ""}
                onClick={() => setTab("contract")}
              >
                Contract
              </button>
              <button
                type="button"
                role="tab"
                aria-selected={tab === "tools"}
                className={tab === "tools" ? "on" : ""}
                onClick={() => setTab("tools")}
              >
                Fork
              </button>
            </nav>
            <div hidden={tab !== "lab"}>
              {state.lab ? (
                <Lab
                  info={state.lab}
                  rpc={fork.rpc}
                  history={state.history}
                  busy={busy}
                  error={error}
                  notes={notes}
                  onRun={run}
                  onPool={(pool) => openLab(state.lab!.token, pool)}
                />
              ) : (
                <LabStart busy={busy} error={error} chain={fork.chain} onOpen={openLab} />
              )}
            </div>
            <div hidden={tab !== "contract"}>
              {error && <div className="alert spaced">{error}</div>}
              <ContractPanel
                key={forkId}
                fork={fork}
                labWallet={state.lab?.wallet}
                initial={contractAddr}
                onState={update}
              />
            </div>
            <div hidden={tab !== "tools"}>
              <ForkTools
                key={forkId}
                fork={fork}
                lab={state.lab}
                version={version}
                active={tab === "tools"}
                onState={update}
              />
            </div>
          </>
        ) : (
          <OpenForm chains={chains} busy={busy} error={error} onOpen={open} />
        )}
      </main>
      <footer className="foot">
        Every write goes to a local Anvil fork with throwaway wallets. Nothing is sent to a real chain.
      </footer>
    </>
  );
}

/** "a, b or c" */
function or(list: string[]) {
  return list.length < 2 ? list.join("") : `${list.slice(0, -1).join(", ")} or ${list[list.length - 1]}`;
}

function LabStart(props: { busy: boolean; error?: string; chain: Chain; onOpen: (token: string) => void }) {
  const { chain } = props;
  const [token, setToken] = useState("");
  const dexes = chain.dexes ?? [];
  if (dexes.length === 0) {
    return (
      <div className="start card">
        <h1>Trade a token</h1>
        <p className="lead">
          {APP} knows no exchanges on {chain.name}, so the trade lab can't trade here. The Contract and Fork tabs work
          on any chain.
        </p>
      </div>
    );
  }
  const valid = /^0x[0-9a-fA-F]{40}$/.test(token.trim());
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (valid && !props.busy) props.onOpen(token.trim());
  };
  return (
    <form className="start card" onSubmit={submit}>
      <h1>Trade a token</h1>
      <p className="lead">
        Paste a token that trades on {or(dexes.map((d) => d.name))} against{" "}
        {or([`W${chain.native}`, ...(chain.stables ?? []).map((s) => s.symbol)])}. {APP} trades in its deepest pool, and
        you get a test wallet that can buy, sell, wait and call the owner's functions, all on this fork.
      </p>
      <input
        className="mono"
        value={token}
        onChange={(e) => setToken(e.target.value)}
        placeholder="0x… token address"
        aria-label="Token address"
        spellCheck={false}
        autoComplete="off"
      />
      {props.error && <div className="alert">{props.error}</div>}
      <button type="submit" className="primary" disabled={!valid || props.busy}>
        {props.busy ? <Spinner /> : "Open the token"}
      </button>
    </form>
  );
}
