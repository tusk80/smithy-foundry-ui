import { Collapsible } from "@base-ui/react/collapsible";
import clsx from "clsx";
import { useEffect, useMemo, useState, type FormEvent } from "react";
import { api } from "./api";
import type { CallRequest, ContractInfo, Fn, Fork, Param, ReadResult, State, TxResult } from "./types";
import { Address, amount, chainK9Report, Chevron, Glyph, K9Card, short, Spinner, Status, ZERO } from "./bits";
import { ValueList } from "./Values";
import { arg, placeholder } from "./params";
import { TxView } from "./TxView";
import { LocalCode } from "./LocalCode";

const KEY_STORE = "etherscan-key";

function loadKey() {
  try {
    return localStorage.getItem(KEY_STORE) ?? "";
  } catch {
    return "";
  }
}

function saveKey(k: string) {
  try {
    if (k) localStorage.setItem(KEY_STORE, k);
    else localStorage.removeItem(KEY_STORE);
  } catch {
    // Private windows can refuse storage; the key then lasts for this page only.
  }
}

/** What one function's last run returned. */
type Outcome = { read: ReadResult } | { tx: TxResult } | { error: string };

type Caller = "me" | "lab" | "owner" | "other";

interface Props {
  fork: Fork;
  labWallet?: string; // the trade lab's wallet, when a token is open
  initial?: string; // an address to load straight away
  onState: (s: State) => void;
}

/** Load any contract on the fork and call its functions as anyone. */
export function ContractPanel({ fork, labWallet, initial, onState }: Props) {
  const [address, setAddress] = useState(initial ?? "");
  const [abi, setAbi] = useState("");
  const [key, setKey] = useState(loadKey);
  const [info, setInfo] = useState<ContractInfo>();
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string>();
  const [as, setAs] = useState<Caller>("me");
  const [other, setOther] = useState("");
  const [filter, setFilter] = useState("");
  const valid = /^0x[0-9a-fA-F]{40}$/.test(address.trim());

  const hasOwner = !!info?.owner && info.owner !== ZERO;
  const callers: { key: Caller; label: string }[] = [
    { key: "me", label: "test wallet" },
    ...(labWallet ? [{ key: "lab" as Caller, label: "lab wallet" }] : []),
    ...(hasOwner ? [{ key: "owner" as Caller, label: "owner" }] : []),
    { key: "other", label: "other" },
  ];
  const from =
    as === "owner" && hasOwner
      ? info!.owner!
      : as === "lab" && labWallet
        ? labWallet
        : as === "other"
          ? other.trim()
          : fork.caller;
  const fromOk = /^0x[0-9a-fA-F]{40}$/.test(from);

  const load = async (e?: FormEvent) => {
    e?.preventDefault();
    if (!valid || loading) return;
    loadNow();
  };

  // Where the contract comes from: an address on the chain, or the user's own code.
  const [mode, setMode] = useState<"chain" | "code">("chain");
  const opened = (got: ContractInfo) => {
    setAddress(got.address);
    setInfo(got);
    setFilter("");
    setError(undefined);
    setMode("chain");
    if (as === "owner" && (!got.owner || got.owner === ZERO)) setAs("me");
  };

  const loadNow = async () => {
    setLoading(true);
    setError(undefined);
    saveKey(key.trim());
    try {
      const got = await api.load({
        address: address.trim(),
        abi: abi.trim() || undefined,
        etherscan_key: key.trim() || undefined,
      });
      setInfo(got);
      setFilter("");
      if (as === "owner" && (!got.owner || got.owner === ZERO)) setAs("me");
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    if (initial) loadNow();
    // Only on mount: a new fork remounts the panel.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const groups = useMemo(() => {
    const fns = (info?.functions ?? []).filter((f) => {
      const q = filter.trim().toLowerCase();
      return !q || f.signature.toLowerCase().includes(q) || f.selector.includes(q);
    });
    return [
      { title: "Read", hint: "view and pure: runs as an eth_call, nothing changes", fns: fns.filter(isRead) },
      { title: "Write", hint: "sends a transaction on the fork; undo takes it back", fns: fns.filter(isWrite) },
      {
        title: "Not sure",
        hint: "named from the bytecode or a signature database, so whether it writes is unknown",
        fns: fns.filter((f) => !isRead(f) && !isWrite(f)),
      },
    ].filter((g) => g.fns.length > 0);
  }, [info, filter]);

  return (
    <div className="cpanel">
      <div className="chips modes" role="radiogroup" aria-label="Where the contract comes from">
        <button
          type="button"
          role="radio"
          aria-checked={mode === "chain"}
          className="chip"
          onClick={() => setMode("chain")}
        >
          A contract on the chain
        </button>
        <button
          type="button"
          role="radio"
          aria-checked={mode === "code"}
          className="chip"
          onClick={() => setMode("code")}
        >
          From your code
        </button>
      </div>
      {mode === "code" ? (
        <LocalCode fork={fork} onState={onState} onOpen={opened} />
      ) : (
        <>
          <form className="line" onSubmit={load}>
            <div className="line__box">
              <label htmlFor="contract-addr" className="k">
                Contract
              </label>
              <input
                id="contract-addr"
                className="line__input mono"
                value={address}
                onChange={(e) => setAddress(e.target.value)}
                placeholder={`Any contract on ${fork.chain.name}: 0x…`}
                spellCheck={false}
                autoComplete="off"
              />
              <button type="submit" className="run" disabled={!valid || loading}>
                {loading ? <Spinner /> : "Load"}
                {!loading && <Glyph name="enter" />}
              </button>
            </div>
            <Collapsible.Root>
              <Collapsible.Trigger className="linkbtn disclose">
                Paste an ABI or add an Etherscan key
                <Glyph name="chev" />
              </Collapsible.Trigger>
              <Collapsible.Panel className="advanced">
                <label className="field">
                  <span className="field__k">ABI (optional)</span>
                  <textarea
                    className="input mono"
                    rows={4}
                    value={abi}
                    onChange={(e) => setAbi(e.target.value)}
                    placeholder='[{"type":"function","name":"owner",…}] or a Foundry artifact'
                    spellCheck={false}
                  />
                  <span className="hint">Used instead of Sourcify and Etherscan when given.</span>
                </label>
                <label className="field">
                  <span className="field__k">Etherscan API key (optional)</span>
                  <input
                    className="input mono"
                    type="password"
                    value={key}
                    onChange={(e) => setKey(e.target.value)}
                    placeholder="for contracts verified only on Etherscan"
                    spellCheck={false}
                    autoComplete="off"
                  />
                  <span className="hint">
                    Kept in this browser only. Without a key the ABI comes from Sourcify, or is read from the bytecode.
                  </span>
                </label>
              </Collapsible.Panel>
            </Collapsible.Root>
            {error && (
              <p className="alert" role="alert">
                {error}
              </p>
            )}
          </form>

          {!info && !loading && (
            <div className="empty">
              <p>Paste a contract address and press Load.</p>
              <p className="dim">
                Verified contracts get their ABI from Sourcify or Etherscan. Proxies are followed to their
                implementation. For unverified code the functions are read from the bytecode and named from a signature
                database.
              </p>
            </div>
          )}

          {info && (
            <>
              <section className="sheet" aria-label="Contract">
                <div className="sheet__head">
                  <h2 className="sheet__name">{info.name || "Unnamed contract"}</h2>
                  <span className={clsx("tag", info.source === "bytecode" && "tag--warn")}>
                    {sourceLabel(info.source)}
                  </span>
                  <Address value={info.address} explorer={fork.chain.explorer} full />
                </div>
                <dl className="kv">
                  <div>
                    <dt>Code</dt>
                    <dd>
                      <span className="mono">{info.code_size.toLocaleString()}</span> bytes
                    </dd>
                  </div>
                  <div>
                    <dt>Balance</dt>
                    <dd>
                      <span className="mono">{amount(info.balance)}</span> {fork.chain.native}
                    </dd>
                  </div>
                  {info.token && (
                    <div>
                      <dt>Token</dt>
                      <dd>
                        {info.token.name} ({info.token.symbol}), {info.token.decimals} decimals
                      </dd>
                    </div>
                  )}
                  <div>
                    <dt>Owner</dt>
                    <dd>
                      {!info.owner ? (
                        <span className="dim">no owner() function</span>
                      ) : info.owner === ZERO ? (
                        <span>
                          renounced <span className="dim mono">0x0000…0000</span>
                        </span>
                      ) : (
                        <Address value={info.owner} explorer={fork.chain.explorer} />
                      )}
                    </dd>
                  </div>
                  <div>
                    <dt>Functions</dt>
                    <dd>
                      {info.functions.length - info.unnamed} named
                      {info.unnamed > 0 && <span className="dim">, {info.unnamed} unnamed</span>}
                    </dd>
                  </div>
                  {info.proxy && (
                    <div className="kv__wide">
                      <dt>Proxy</dt>
                      <dd className="stack">
                        <span className="warn-line">
                          <Glyph name="warn" />
                          {info.proxy.kind}: its code can change
                        </span>
                        <Address
                          value={info.proxy.implementation}
                          explorer={fork.chain.explorer}
                          label="implementation"
                        />
                        {info.proxy.beacon && (
                          <Address value={info.proxy.beacon} explorer={fork.chain.explorer} label="beacon" />
                        )}
                        {info.proxy.admin && (
                          <Address value={info.proxy.admin} explorer={fork.chain.explorer} label="admin" />
                        )}
                      </dd>
                    </div>
                  )}
                </dl>
                {info.notes && info.notes.length > 0 && (
                  <ul className="notes">
                    {info.notes.map((n, i) => (
                      <li key={i}>{n}</li>
                    ))}
                  </ul>
                )}
                {info.token && chainK9Report(fork.chain.id, info.address) && (
                  <K9Card
                    href={chainK9Report(fork.chain.id, info.address)!}
                    title={`Thinking of buying ${info.token.symbol || "this token"}?`}
                    cta="Check it on ChainK9"
                  >
                    ChainK9 checks it for traps before you buy: it really trades it on a fork, waits, and tries the
                    owner's powers.
                  </K9Card>
                )}
                <div className="callas">
                  <span className="k" id="callas-k">
                    Call as
                  </span>
                  <div className="chips" role="radiogroup" aria-labelledby="callas-k">
                    {callers.map((c) => (
                      <button
                        type="button"
                        key={c.key}
                        role="radio"
                        aria-checked={as === c.key}
                        className="chip"
                        onClick={() => setAs(c.key)}
                      >
                        {c.label}
                      </button>
                    ))}
                  </div>
                  {as === "other" ? (
                    <input
                      className="input mono"
                      value={other}
                      onChange={(e) => setOther(e.target.value)}
                      placeholder="0x… any address, impersonated"
                      aria-label="Caller address"
                      spellCheck={false}
                      autoComplete="off"
                    />
                  ) : (
                    <span className="hint">
                      <span className="mono">{short(from)}</span>{" "}
                      {as === "me"
                        ? `was given 1000 ${fork.chain.native} on the fork`
                        : as === "lab"
                          ? "is the trade lab's wallet, with what it bought"
                          : "is impersonated"}
                    </span>
                  )}
                </div>
              </section>

              {info.functions.length > 8 && (
                <input
                  className="input filter"
                  value={filter}
                  onChange={(e) => setFilter(e.target.value)}
                  placeholder="Filter functions by name or selector"
                  aria-label="Filter functions"
                  spellCheck={false}
                />
              )}
              {groups.map((g) => (
                <section className="fgroup" key={g.title} aria-label={g.title}>
                  <div className="fgroup__h">
                    <h3 className="k">{g.title}</h3>
                    <span className="hint">{g.hint}</span>
                  </div>
                  <ul className="list">
                    {g.fns.map((f) => (
                      <FnRow
                        key={f.selector + f.signature}
                        f={f}
                        address={info.address}
                        from={fromOk ? from : ""}
                        native={fork.chain.native}
                        token={info.token}
                        onState={onState}
                      />
                    ))}
                  </ul>
                </section>
              ))}
              {info.functions.length === 0 && <p className="empty">No functions found in this contract's code.</p>}
              <RawCall address={info.address} from={fromOk ? from : ""} native={fork.chain.native} onState={onState} />
            </>
          )}
        </>
      )}
    </div>
  );
}

function isRead(f: Fn) {
  return f.mutability === "view" || f.mutability === "pure";
}

function isWrite(f: Fn) {
  return f.mutability === "nonpayable" || f.mutability === "payable";
}

function sourceLabel(s: string) {
  return s === "bytecode" ? "unverified" : s;
}

interface RowProps {
  f: Fn;
  address: string;
  from: string;
  native: string;
  token?: { symbol: string; decimals: number };
  onState: (s: State) => void;
}

function FnRow({ f, address, from, native, token, onState }: RowProps) {
  const [open, setOpen] = useState(false);
  const [sig, setSig] = useState("");
  const [args, setArgs] = useState<string[]>([]);
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [out, setOut] = useState<Outcome>();
  const unnamed = !f.name;
  const inputs = unnamed ? paramsOf(sig) : f.inputs;
  const read = isRead(f);

  const request = (): CallRequest => ({
    address,
    selector: f.selector,
    signature: unnamed ? sig.trim() || undefined : undefined,
    args: inputs.map((p, i) => arg(p, args[i] ?? "")),
    from,
    value: value.trim() || undefined,
  });

  const run = async (kind: "read" | "send") => {
    setBusy(true);
    setOut(undefined);
    try {
      if (kind === "read") {
        setOut({ read: await api.read(request()) });
      } else {
        const r = await api.send(request());
        setOut({ tx: r.result });
        onState(r);
      }
    } catch (e) {
      setOut({ error: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  const submit = (e: FormEvent) => {
    e.preventDefault();
    run(read ? "read" : "send");
  };

  return (
    <Collapsible.Root render={<li />} className="fn" open={open} onOpenChange={setOpen}>
      <Collapsible.Trigger className="fn__head">
        <code className="fn__sig mono">
          {unnamed ? <span className="dim">unnamed</span> : <b>{f.name}</b>}
          {!unnamed && <span className="dim">({f.inputs.map((p) => p.type).join(", ")})</span>}
        </code>
        <code className="fn__sel mono">{f.selector}</code>
        <span className="fn__tags">
          {f.mutability === "payable" && <span className="tag tag--warn">payable</span>}
          {f.guessed && !unnamed && (
            <span className="tag" title="named by a signature database, not a verified ABI">
              guessed
            </span>
          )}
          {f.proxy && <span className="tag">proxy's own</span>}
        </span>
        <Chevron />
      </Collapsible.Trigger>
      <Collapsible.Panel render={<form onSubmit={submit} />} className="fn__body">
        {unnamed && (
          <label className="field">
            <span className="field__k">Signature</span>
            <input
              className="input mono"
              value={sig}
              onChange={(e) => setSig(e.target.value)}
              placeholder={`a signature whose selector is ${f.selector}, e.g. setFee(uint256)`}
              spellCheck={false}
              autoComplete="off"
            />
          </label>
        )}
        {inputs.map((p, i) => {
          const set = (v: string) => {
            const next = [...args];
            next[i] = v;
            setArgs(next);
          };
          const scale = token && token.decimals > 0 && /^uint/.test(p.type) && !p.type.endsWith("]");
          return (
            <label className="field" key={i}>
              <span className="field__k">
                <span className="mono">{p.name || `argument ${i + 1}`}</span> <span className="dim mono">{p.type}</span>
              </span>
              <span className="input-row">
                <input
                  className="input mono"
                  value={args[i] ?? ""}
                  onChange={(e) => set(e.target.value)}
                  placeholder={placeholder(p)}
                  spellCheck={false}
                  autoComplete="off"
                />
                {scale && (
                  <button
                    type="button"
                    className="btn"
                    title={`Turn whole ${token.symbol} into raw units (× 10^${token.decimals})`}
                    disabled={toUnits(args[i] ?? "", token.decimals) === undefined}
                    onClick={() => set(toUnits(args[i] ?? "", token.decimals)!)}
                  >
                    ×10^{token.decimals}
                  </button>
                )}
              </span>
            </label>
          );
        })}
        {(f.mutability === "payable" || f.mutability === "unknown") && (
          <label className="field">
            <span className="field__k">Send {native} (optional)</span>
            <input
              className="input mono"
              value={value}
              onChange={(e) => setValue(e.target.value)}
              placeholder="0"
              inputMode="decimal"
            />
          </label>
        )}
        <div className="acts-row">
          {read ? (
            <button type="submit" className="run" disabled={busy || !from}>
              {busy ? <Spinner /> : "Read"}
            </button>
          ) : (
            <>
              <button type="button" className="btn" disabled={busy || !from} onClick={() => run("read")}>
                Simulate
              </button>
              <button type="submit" className="run" disabled={busy || !from}>
                {busy ? <Spinner /> : "Send on the fork"}
              </button>
            </>
          )}
          {!from && <span className="hint">Enter a valid caller address first.</span>}
        </div>
        {out && <OutcomeView out={out} />}
      </Collapsible.Panel>
    </Collapsible.Root>
  );
}

/** "1.5" with 18 decimals -> "1500000000000000000"; undefined when it is not a plain amount. */
function toUnits(text: string, decimals: number): string | undefined {
  const m = text.trim().match(/^(\d*)(?:\.(\d*))?$/);
  if (!m || (m[1] === "" && !m[2])) return undefined;
  const frac = (m[2] ?? "").replace(/0+$/, "");
  if (frac.length > decimals) return undefined;
  const raw = BigInt((m[1] || "0") + frac.padEnd(decimals, "0"));
  return raw.toString();
}

/** Rough input list from a typed signature, for unnamed selectors: the server checks it properly. */
function paramsOf(sig: string): Param[] {
  const m = sig.trim().match(/^[A-Za-z_$][\w$]*\((.*)\)$/);
  if (!m || m[1].trim() === "") return [];
  const parts: string[] = [];
  let depth = 0;
  let cur = "";
  for (const ch of m[1]) {
    if (ch === "(") depth++;
    if (ch === ")") depth--;
    if (ch === "," && depth === 0) {
      parts.push(cur.trim());
      cur = "";
    } else cur += ch;
  }
  parts.push(cur.trim());
  return parts.map((t) => ({ name: "", type: t.split(/\s+/)[0] }));
}

function OutcomeView({ out }: { out: Outcome }) {
  if ("error" in out)
    return (
      <p className="alert" role="alert">
        {out.error}
      </p>
    );
  if ("tx" in out) return <TxView r={out.tx} />;
  const r = out.read;
  return (
    <div className="readout">
      {r.ok ? (
        <>
          <p className="readout__h">
            <Status tone="ok">returned</Status>
            <span className="dim">nothing on the fork changed</span>
          </p>
          {r.outputs ? <ValueList values={r.outputs} /> : <code className="raw mono">{r.raw || "0x"}</code>}
        </>
      ) : r.reason ? (
        <div className="why why--flat">
          <p className="why__msg">
            <span className="why__k">Reverts</span>
            <code className="mono">{r.reason}</code>
          </p>
        </div>
      ) : (
        <p className="alert">{r.error}</p>
      )}
    </div>
  );
}

function RawCall({ address, from, native, onState }: Omit<RowProps, "f">) {
  const [data, setData] = useState("");
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [out, setOut] = useState<Outcome>();
  const ok = /^0x([0-9a-fA-F]{2})*$/.test(data.trim());

  const run = async (kind: "read" | "send") => {
    const req: CallRequest = {
      address,
      selector: "",
      args: [],
      data: data.trim(),
      from,
      value: value.trim() || undefined,
    };
    setBusy(true);
    setOut(undefined);
    try {
      if (kind === "read") setOut({ read: await api.read(req) });
      else {
        const r = await api.send(req);
        setOut({ tx: r.result });
        onState(r);
      }
    } catch (e) {
      setOut({ error: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };

  return (
    <Collapsible.Root className="fgroup raw-call">
      <Collapsible.Trigger className="raw-call__head">
        <span className="k">Raw calldata</span>
        <span className="hint">send any bytes, for calls the list above does not cover</span>
        <Chevron />
      </Collapsible.Trigger>
      <Collapsible.Panel className="sheet fn__body">
        <label className="field">
          <span className="field__k">Calldata</span>
          <input
            className="input mono"
            value={data}
            onChange={(e) => setData(e.target.value)}
            placeholder="0xa9059cbb…"
            spellCheck={false}
            autoComplete="off"
          />
        </label>
        <label className="field">
          <span className="field__k">Send {native} (optional)</span>
          <input
            className="input mono"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="0"
            inputMode="decimal"
          />
        </label>
        <div className="acts-row">
          <button type="button" className="btn" disabled={busy || !ok || !from} onClick={() => run("read")}>
            Simulate
          </button>
          <button type="button" className="run" disabled={busy || !ok || !from} onClick={() => run("send")}>
            {busy ? <Spinner /> : "Send on the fork"}
          </button>
        </div>
        {out && <OutcomeView out={out} />}
      </Collapsible.Panel>
    </Collapsible.Root>
  );
}
