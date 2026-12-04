import { Collapsible } from "@base-ui/react/collapsible";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { api } from "./api";
import type { BuildReply, BuiltContract, ContractInfo, Fork, Setup, State, TxResult } from "./types";
import { Chevron, Glyph, Spinner, Status } from "./bits";
import { arg, constructorOf, placeholder } from "./params";
import { TxView } from "./TxView";
import { APP } from "./name";

const isAddr = (s: string) => /^0x[0-9a-fA-F]{40}$/.test(s.trim());

interface Props {
  fork: Fork;
  onState: (s: State) => void;
  /** Shows a contract in the panel, as if its address had been loaded. */
  onOpen: (info: ContractInfo) => void;
}

/**
 * The user's own Solidity: built with forge, then deployed on the fork, used to read a contract
 * already there, or put in place of one's code.
 */
export function LocalCode({ fork, onState, onOpen }: Props) {
  const [path, setPath] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const [built, setBuilt] = useState<BuildReply & { from: string }>();
  const [setup, setSetup] = useState<Setup>();
  const file = useRef<HTMLInputElement>(null);

  useEffect(() => {
    api.setup().then(setSetup, () => {});
  }, []);

  const build = async (req: { path?: string; name?: string; source?: string }, from: string) => {
    setBusy(true);
    setError(undefined);
    try {
      setBuilt({ ...(await api.build(req)), from });
    } catch (e) {
      setBuilt(undefined);
      setError((e as Error).message);
      api.setup().then(setSetup, () => {});
    } finally {
      setBusy(false);
    }
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (path.trim() && !busy) build({ path: path.trim() }, path.trim());
  };

  if (setup?.forge_needed)
    return <GetForge setup={setup} onReady={() => setSetup({ ...setup, forge_needed: false })} />;

  return (
    <div className="local">
      <form className="line" onSubmit={submit}>
        <div className="line__box">
          <label htmlFor="code-path" className="k">
            Code
          </label>
          <input
            id="code-path"
            className="line__input mono"
            value={path}
            onChange={(e) => setPath(e.target.value)}
            placeholder="Path to a .sol file, a folder or a Foundry project"
            spellCheck={false}
            autoComplete="off"
          />
          <button type="submit" className="run" disabled={!path.trim() || busy}>
            {busy ? <Spinner /> : "Build"}
            {!busy && <Glyph name="enter" />}
          </button>
        </div>
        <div className="local__more">
          <button type="button" className="btn" onClick={() => file.current?.click()} disabled={busy}>
            <Glyph name="load" />
            Choose a .sol file
          </button>
          <span className="hint">
            {APP} builds it with forge in a temporary folder: nothing is written into your project. In a Foundry
            project, imports and remappings work as usual; a single chosen file can only import files in itself.
          </span>
        </div>
        <input
          ref={file}
          type="file"
          accept=".sol"
          hidden
          onChange={async (e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) build({ name: f.name, source: await f.text() }, f.name);
          }}
        />
      </form>

      {error && <pre className="build-log">{error}</pre>}

      {built && (
        <section className="fgroup" aria-label="Built contracts">
          <div className="fgroup__h">
            <h3 className="k">Built</h3>
            <span className="hint">
              {built.contracts.length} contract{built.contracts.length === 1 ? "" : "s"} from{" "}
              <code className="mono">{built.from.split(/[\\/]/).pop()}</code>
              {built.project && (
                <>
                  , in the Foundry project at <code className="mono">{built.root}</code>
                </>
              )}
            </span>
          </div>
          <ul className="list">
            {built.contracts.map((c) => (
              <BuiltRow
                key={`${built.from}:${c.id}`}
                c={c}
                fork={fork}
                onState={onState}
                onOpen={onOpen}
                open={built.contracts.length === 1}
              />
            ))}
          </ul>
          {built.skipped?.map((s) => (
            <p className="hint" key={s}>
              Left out: {s}
            </p>
          ))}
        </section>
      )}
    </div>
  );
}

type Action = "deploy" | "attach" | "code";

const actions: { key: Action; label: string }[] = [
  { key: "deploy", label: "Deploy it new" },
  { key: "attach", label: "Read a contract with it" },
  { key: "code", label: "Put it at an address" },
];

function BuiltRow(props: {
  c: BuiltContract;
  fork: Fork;
  onState: (s: State) => void;
  onOpen: (info: ContractInfo) => void;
  open: boolean;
}) {
  const { c, fork, onState, onOpen } = props;
  const ctor = constructorOf(c.abi);
  const [open, setOpen] = useState(props.open);
  const [action, setAction] = useState<Action>("deploy");
  const [args, setArgs] = useState<string[]>([]);
  const [value, setValue] = useState("");
  const [as, setAs] = useState("");
  const [target, setTarget] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const [result, setResult] = useState<TxResult>();
  const [done, setDone] = useState<string>();
  const from = as.trim() || fork.caller;

  const run = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    setResult(undefined);
    setDone(undefined);
    try {
      if (action === "deploy") {
        const r = await api.deploy({
          id: c.id,
          args: ctor.inputs.map((p, i) => arg(p, args[i] ?? "")),
          from,
          value: value.trim() || undefined,
        });
        onState(r);
        setResult(r.result);
      } else if (action === "attach") {
        onOpen(await api.attach({ id: c.id, address: target.trim() }));
      } else {
        const r = await api.putCode({ id: c.id, address: target.trim() });
        onState(r);
        setDone(r.change.label);
      }
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const ready = action === "deploy" ? isAddr(from) : isAddr(target);
  return (
    <Collapsible.Root render={<li />} className="fn" open={open} onOpenChange={setOpen}>
      <Collapsible.Trigger className="fn__head">
        <code className="fn__sig mono">
          <b>{c.name}</b>
          <span className="dim">({ctor.inputs.map((p) => p.type).join(", ")})</span>
        </code>
        <span className="fn__sel mono">{c.file}</span>
        <span className="fn__tags">{ctor.payable && <span className="tag tag--warn">payable</span>}</span>
        <Chevron />
      </Collapsible.Trigger>
      <Collapsible.Panel render={<form onSubmit={run} />} className="fn__body">
        <div className="chips" role="radiogroup" aria-label={`What to do with ${c.name}`}>
          {actions.map((a) => (
            <button
              type="button"
              key={a.key}
              role="radio"
              aria-checked={action === a.key}
              className="chip"
              onClick={() => setAction(a.key)}
            >
              {a.label}
            </button>
          ))}
        </div>

        {action === "deploy" && (
          <>
            {ctor.inputs.map((p, i) => (
              <label className="field" key={i}>
                <span className="field__k">
                  <span className="mono">{p.name || `argument ${i + 1}`}</span>{" "}
                  <span className="dim mono">{p.type}</span>
                </span>
                <input
                  className="input mono"
                  value={args[i] ?? ""}
                  onChange={(e) => {
                    const next = [...args];
                    next[i] = e.target.value;
                    setArgs(next);
                  }}
                  placeholder={placeholder(p)}
                  spellCheck={false}
                  autoComplete="off"
                />
              </label>
            ))}
            {ctor.payable && (
              <label className="field">
                <span className="field__k">Send {fork.chain.native} (optional)</span>
                <input
                  className="input mono"
                  value={value}
                  onChange={(e) => setValue(e.target.value)}
                  placeholder="0"
                />
              </label>
            )}
            <label className="field">
              <span className="field__k">Deploy as</span>
              <input
                className="input mono"
                value={as}
                onChange={(e) => setAs(e.target.value)}
                placeholder={`${fork.caller} (the test wallet)`}
                spellCheck={false}
                autoComplete="off"
              />
              <span className="hint">The deployer is msg.sender in the constructor, so usually the owner.</span>
            </label>
          </>
        )}

        {action !== "deploy" && (
          <label className="field">
            <span className="field__k">Contract address</span>
            <input
              className="input mono"
              value={target}
              onChange={(e) => setTarget(e.target.value)}
              placeholder="0x…"
              spellCheck={false}
              autoComplete="off"
            />
            <span className="hint">
              {action === "attach"
                ? `Opens that contract in the panel with ${c.name}'s functions, events and errors. Nothing on the fork changes: useful for an unverified contract whose source you have.`
                : `Replaces that address's code with ${c.name}'s, keeping its storage and balance, so your version runs on its real state. The constructor does not run, so values it sets, such as immutables, stay empty. Undo takes it back.`}
            </span>
          </label>
        )}

        <div className="acts-row">
          <button type="submit" className="run" disabled={busy || !ready}>
            {busy ? (
              <Spinner />
            ) : action === "deploy" ? (
              "Deploy on the fork"
            ) : action === "attach" ? (
              "Open it"
            ) : (
              "Replace the code"
            )}
          </button>
        </div>

        {error && (
          <p className="alert" role="alert">
            {error}
          </p>
        )}
        {done && (
          <div className="change" role="status">
            <Status tone="ok">{done}</Status>
            <button
              type="button"
              className="linkbtn"
              onClick={() => api.attach({ id: c.id, address: target.trim() }).then(onOpen, (e) => setError(e.message))}
            >
              Open it in the panel
            </button>
          </div>
        )}
        {result && (
          <>
            <TxView r={result} />
            {result.ok && (
              <button
                type="button"
                className="run run--wide"
                onClick={() => api.load({ address: result.to }).then(onOpen, (e) => setError(e.message))}
              >
                Open {c.name} in the panel
                <Glyph name="enter" />
              </button>
            )}
          </>
        )}
      </Collapsible.Panel>
    </Collapsible.Root>
  );
}

/** Building needs forge; offers the same download as Anvil's, which brings forge with it. */
function GetForge({ setup, onReady }: { setup: Setup; onReady: () => void }) {
  const [s, setS] = useState(setup);
  const [error, setError] = useState<string>();
  const downloading = s.status === "downloading";
  useEffect(() => {
    if (!downloading) return;
    const t = setInterval(() => {
      api.setup().then(
        (next) => {
          setS(next);
          if (!next.forge_needed) onReady();
        },
        (e) => setError((e as Error).message),
      );
    }, 400);
    return () => clearInterval(t);
  }, [downloading, onReady]);
  const share = s.total > 0 ? Math.min(100, (s.done / s.total) * 100) : 0;
  return (
    <div className="sheet">
      <h2 className="sheet__name">Building needs forge</h2>
      <p className="lead">
        {APP} builds your Solidity with forge, from Foundry's toolkit, and it isn't on this computer yet. The download
        is Foundry {s.version} from its official GitHub releases (about 130 MB), checked against its published SHA-256;{" "}
        {APP} keeps only forge and anvil, in <code className="mono">{s.dir}</code>.
      </p>
      {downloading ? (
        <div className="setup__progress" role="status">
          <div className="setup__bar" aria-hidden="true">
            <span style={{ width: `${share}%` }} />
          </div>
          <span className="hint">
            <Spinner />{" "}
            {s.total > 0
              ? `${(s.done / 1e6).toFixed(0)} MB of ${(s.total / 1e6).toFixed(0)} MB`
              : "Starting the download…"}
          </span>
        </div>
      ) : (
        <button
          type="button"
          className="run run--wide"
          disabled={!s.archive}
          onClick={() => api.startSetup().then(setS, (e) => setError((e as Error).message))}
        >
          {s.status === "failed" ? "Try again" : "Download forge"}
          <Glyph name="enter" />
        </button>
      )}
      {(s.status === "failed" || error) && <p className="alert">{s.error || error}</p>}
    </div>
  );
}
