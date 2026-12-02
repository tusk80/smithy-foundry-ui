import { AlertDialog } from "@base-ui/react/alert-dialog";
import { Tabs } from "@base-ui/react/tabs";
import { useCallback, useEffect, useState } from "react";
import { api } from "./api";
import type { Chain, Result, Setup, State } from "./types";
import { Glyph, K9Mark, Logo } from "./bits";
import { APP } from "./name";
import { OpenForm } from "./OpenForm";
import { SetupPage } from "./Setup";
import { Lab, LabStart } from "./Lab";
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
  // Bumped on close so the panels start empty on the next fork.
  const [forkId, setForkId] = useState(0);
  // Bumped on every change to the fork, so the fork tools' block list re-reads.
  const [version, setVersion] = useState(0);
  const update = (s: State) => {
    setState(s);
    setVersion((v) => v + 1);
  };

  // Whether anvil still has to be downloaded; undefined until known.
  const [setup, setSetup] = useState<Setup>();
  const ready = useCallback(() => setSetup((s) => s && { ...s, needed: false }), []);

  useEffect(() => {
    api.chains().then(setChains, (e) => setError(String(e.message ?? e)));
    api.state().then(setState, (e) => setError(e.message));
    api.setup().then(setSetup, (e) => setError(e.message));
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
      // Undo, reset and status leave no row in the history; show what they said instead.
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

  // Smithy stopped from the page: there is nothing left to talk to.
  const [stopped, setStopped] = useState(false);
  const quit = async () => {
    try {
      await api.quit();
      setStopped(true);
    } catch (e) {
      setError((e as Error).message);
    }
  };
  if (stopped) {
    return (
      <div className="main">
        <div className="start">
          <h1>Smithy has stopped</h1>
          <p className="lead">
            Its fork is gone and nothing is running any more. You can close this tab, and start {APP} again whenever you
            need it.
          </p>
        </div>
      </div>
    );
  }

  const fork = state?.fork;
  const nothingToUndo = busy || !state || state.history.length === 0;
  return (
    <Tabs.Root className="app" value={tab} onValueChange={(v) => setTab(v as Tab)}>
      <header className="top">
        <div className="top__bar">
          <div className="brand">
            <Logo />
            <span className="brand__name">{APP}</span>
          </div>
          <a
            className="k9btn"
            href="https://chaink9.com"
            target="_blank"
            rel="noreferrer"
            title="ChainK9 checks tokens for traps"
          >
            <K9Mark />
            <span>
              <span className="k9btn__long">Scan a token on </span>ChainK9
            </span>
            <Glyph name="out" />
          </a>
          {fork && (
            <>
              <Tabs.List className="tabs" aria-label="Panels">
                <Tabs.Tab className="tab" value="lab">
                  Trade lab
                </Tabs.Tab>
                <Tabs.Tab className="tab" value="contract">
                  Contract
                </Tabs.Tab>
                <Tabs.Tab className="tab" value="tools">
                  Fork
                </Tabs.Tab>
              </Tabs.List>
              <p className="fork" title={`Forked from ${fork.rpc}`}>
                <span className="fork__dot" aria-hidden="true" />
                <span>
                  {fork.chain.name} fork <span className="fork__at">at block</span>{" "}
                  <span className="mono fork__block">{fork.block.toLocaleString("en-US")}</span>
                </span>
              </p>
              <div className="acts">
                <button
                  type="button"
                  className="btn"
                  onClick={() => rewind("undo")}
                  disabled={nothingToUndo}
                  title="Take back the last step, call or fork tool"
                  aria-label="Undo the last change"
                >
                  <Glyph name="undo" />
                  <span className="btn__label">Undo</span>
                </button>
                <button
                  type="button"
                  className="btn"
                  onClick={() => rewind("reset")}
                  disabled={nothingToUndo}
                  title="Go back to the fork's first block"
                  aria-label="Reset the fork"
                >
                  <Glyph name="reset" />
                  <span className="btn__label">Reset</span>
                </button>
                <AlertDialog.Root>
                  <AlertDialog.Trigger className="btn" disabled={busy} aria-label="Close the fork">
                    <Glyph name="close" />
                    <span className="btn__label">Close fork</span>
                  </AlertDialog.Trigger>
                  <AlertDialog.Portal>
                    <AlertDialog.Backdrop className="backdrop" />
                    <AlertDialog.Popup className="dialog">
                      <AlertDialog.Title className="dialog__title">Close this fork?</AlertDialog.Title>
                      <AlertDialog.Description className="dialog__desc">
                        Its Anvil node stops and everything done on it is dropped. Save a state file on the Fork tab
                        first to keep it. The real chain is never touched.
                      </AlertDialog.Description>
                      <div className="dialog__acts">
                        <AlertDialog.Close className="btn">Keep it open</AlertDialog.Close>
                        <AlertDialog.Close className="run" onClick={close}>
                          Close fork
                        </AlertDialog.Close>
                      </div>
                    </AlertDialog.Popup>
                  </AlertDialog.Portal>
                </AlertDialog.Root>
              </div>
            </>
          )}
        </div>
      </header>

      {state && fork ? (
        <>
          <Tabs.Panel value="lab" keepMounted className="panel">
            {state.lab ? (
              <Lab
                key={`${forkId}:${state.lab.token}`}
                info={state.lab}
                history={state.history}
                busy={busy}
                error={error}
                notes={notes}
                onRun={run}
                onPool={(pool) => openLab(state.lab!.token, pool)}
              />
            ) : (
              <div className="main">
                <LabStart busy={busy} error={error} chain={fork.chain} onOpen={openLab} />
              </div>
            )}
          </Tabs.Panel>
          <Tabs.Panel value="contract" keepMounted className="panel">
            <div className="main">
              {error && <p className="alert spaced">{error}</p>}
              <ContractPanel
                key={forkId}
                fork={fork}
                labWallet={state.lab?.wallet}
                initial={contractAddr}
                onState={update}
              />
            </div>
          </Tabs.Panel>
          <Tabs.Panel value="tools" keepMounted className="panel">
            <div className="main">
              {error && <p className="alert spaced">{error}</p>}
              <ForkTools
                key={forkId}
                fork={fork}
                lab={state.lab}
                version={version}
                active={tab === "tools"}
                onState={update}
              />
            </div>
          </Tabs.Panel>
        </>
      ) : (
        <div className="main">
          {setup?.needed ? (
            <SetupPage initial={setup} onReady={ready} />
          ) : (
            <OpenForm chains={chains} busy={busy} error={error} onOpen={open} />
          )}
        </div>
      )}
      <footer className="foot">
        <p>Every write goes to a local Anvil fork with throwaway wallets. Nothing is sent to a real chain.</p>
        <p className="foot__k9">
          <K9Mark />
          <span>
            Smithy is made by{" "}
            <a href="https://chaink9.com" target="_blank" rel="noreferrer">
              ChainK9
            </a>
            . Want every trap check on a token at once? ChainK9 scans it for you.
          </span>
        </p>
        <AlertDialog.Root>
          <AlertDialog.Trigger className="linkbtn foot__quit">Quit Smithy</AlertDialog.Trigger>
          <AlertDialog.Portal>
            <AlertDialog.Backdrop className="backdrop" />
            <AlertDialog.Popup className="dialog">
              <AlertDialog.Title className="dialog__title">Quit Smithy?</AlertDialog.Title>
              <AlertDialog.Description className="dialog__desc">
                Smithy stops running on this computer, and its fork closes with it. Save a state file on the Fork tab
                first to keep what you did.
              </AlertDialog.Description>
              <div className="dialog__acts">
                <AlertDialog.Close className="btn">Keep running</AlertDialog.Close>
                <AlertDialog.Close className="run" onClick={quit}>
                  Quit Smithy
                </AlertDialog.Close>
              </div>
            </AlertDialog.Popup>
          </AlertDialog.Portal>
        </AlertDialog.Root>
      </footer>
    </Tabs.Root>
  );
}
