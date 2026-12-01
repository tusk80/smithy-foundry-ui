import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from "react";
import { api } from "./api";
import type { Blocks, Change, ChangeReply, Fork, Info, State, Word } from "./types";
import { Address, amount, Glyph, short, Spinner, Status } from "./bits";
import { APP } from "./name";

const isAddr = (s: string) => /^0x[0-9a-fA-F]{40}$/.test(s.trim());

interface Props {
  fork: Fork;
  lab: Info | null;
  /** Bumped whenever the fork changes elsewhere (a step, a call, undo), so the block list re-reads. */
  version: number;
  active: boolean; // the tab is showing
  onState: (s: State) => void;
}

/** What a tool card shows after it ran: the change, or why it failed. */
type Outcome = { change?: Change; error?: string } | undefined;

function useTool(onState: (s: State) => void, after: () => void) {
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<Outcome>();
  const run = async (fn: () => Promise<ChangeReply>) => {
    setBusy(true);
    setOutcome(undefined);
    try {
      const out = await fn();
      onState(out);
      setOutcome({ change: out.change });
      after();
    } catch (e) {
      setOutcome({ error: (e as Error).message });
    } finally {
      setBusy(false);
    }
  };
  return { busy, outcome, run, setOutcome };
}

function Result({ outcome }: { outcome: Outcome }) {
  if (!outcome) return null;
  if (outcome.error)
    return (
      <p className="alert" role="alert">
        {outcome.error}
      </p>
    );
  const c = outcome.change!;
  return (
    <div className="change" role="status">
      <Status tone="ok">{c.label}</Status>
      {c.lines?.map((l, i) => (
        <span key={i} className="change__line mono">
          {l}
        </span>
      ))}
    </div>
  );
}

/** Buttons that fill an address field with an address the fork knows. */
function Picks({ items, onPick }: { items: { label: string; value?: string }[]; onPick: (v: string) => void }) {
  const shown = items.filter((i) => i.value);
  if (shown.length === 0) return null;
  return (
    <div className="chips">
      {shown.map((i) => (
        <button type="button" key={i.label} className="chip chip--sm" onClick={() => onPick(i.value!)}>
          {i.label}
        </button>
      ))}
    </div>
  );
}

function Card({ title, hint, children }: { title: string; hint: string; children: ReactNode }) {
  return (
    <section className="tool">
      <header className="tool__h">
        <h2 className="tool__title">{title}</h2>
        <p className="hint">{hint}</p>
      </header>
      {children}
    </section>
  );
}

export function ForkTools({ fork, lab, version, active, onState }: Props) {
  const [blocks, setBlocks] = useState<Blocks>();
  const [blocksError, setBlocksError] = useState<string>();
  const [loadingBlocks, setLoadingBlocks] = useState(false);
  const refresh = useCallback(() => {
    setLoadingBlocks(true);
    api
      .blocks()
      .then((b) => {
        setBlocks(b);
        setBlocksError(undefined);
      })
      .catch((e) => setBlocksError((e as Error).message))
      .finally(() => setLoadingBlocks(false));
  }, []);
  useEffect(() => {
    if (active) refresh();
  }, [refresh, version, active]);

  const wallets = [
    { label: "test wallet", value: fork.caller },
    { label: "lab wallet", value: lab?.wallet },
  ];
  const tokens = [
    { label: lab?.symbol || "lab token", value: lab?.token },
    ...(fork.chain.stables ?? []).map((s) => ({ label: s.symbol, value: s.address })),
  ];

  return (
    <div className="tools">
      <div className="tools-col">
        <BalanceTool fork={fork} wallets={wallets} tokens={tokens} onState={onState} after={refresh} />
        <StorageTool picks={tokens.slice(0, 1)} onState={onState} after={refresh} />
        <CodeTool onState={onState} after={refresh} />
      </div>
      <div className="tools-col">
        <ClockTool blocks={blocks} onState={onState} after={refresh} />
        <StateTool onState={onState} after={refresh} />
        <BlockList fork={fork} blocks={blocks} error={blocksError} loading={loadingBlocks} onRefresh={refresh} />
      </div>
    </div>
  );
}

type ToolProps = { onState: (s: State) => void; after: () => void };
type Pick = { label: string; value?: string };

function BalanceTool({
  fork,
  wallets,
  tokens,
  onState,
  after,
}: ToolProps & { fork: Fork; wallets: Pick[]; tokens: Pick[] }) {
  const [holder, setHolder] = useState("");
  const [token, setToken] = useState("");
  const [value, setValue] = useState("1000");
  const { busy, outcome, run } = useTool(onState, after);
  const valid = isAddr(holder) && (token.trim() === "" || isAddr(token)) && value.trim() !== "";
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (valid && !busy)
      run(() => api.setBalance({ address: holder.trim(), token: token.trim() || undefined, amount: value.trim() }));
  };
  return (
    <Card
      title="Balances"
      hint={`Give any address an exact amount of ${fork.chain.native} or of a token. ${APP} finds the storage slot the token's balanceOf reads and writes it.`}
    >
      <form className="tool-form" onSubmit={submit}>
        <label className="field">
          <span className="field__k">Address</span>
          <input
            className="input mono"
            value={holder}
            onChange={(e) => setHolder(e.target.value)}
            placeholder="0x…"
            spellCheck={false}
          />
          <Picks items={wallets} onPick={setHolder} />
        </label>
        <label className="field">
          <span className="field__k">Token</span>
          <input
            className="input mono"
            value={token}
            onChange={(e) => setToken(e.target.value)}
            placeholder={`empty: ${fork.chain.native}`}
            spellCheck={false}
          />
          <Picks items={tokens} onPick={setToken} />
        </label>
        <label className="field">
          <span className="field__k">Amount, in whole units</span>
          <input className="input mono" value={value} onChange={(e) => setValue(e.target.value)} inputMode="decimal" />
        </label>
        <button type="submit" className="run" disabled={!valid || busy}>
          {busy ? <Spinner /> : "Set the balance"}
        </button>
      </form>
      <Result outcome={outcome} />
    </Card>
  );
}

function StorageTool({ picks, onState, after }: ToolProps & { picks: Pick[] }) {
  const [address, setAddress] = useState("");
  const [slot, setSlot] = useState("0");
  const [key, setKey] = useState("");
  const [value, setValue] = useState("");
  const [word, setWord] = useState<Word>();
  const [readError, setReadError] = useState<string>();
  const [reading, setReading] = useState(false);
  const { busy, outcome, run, setOutcome } = useTool(onState, after);
  const where = { address: address.trim(), slot: slot.trim(), key: key.trim() || undefined };
  const ready = isAddr(address) && slot.trim() !== "";

  const read = async () => {
    setReading(true);
    setReadError(undefined);
    setOutcome(undefined);
    try {
      const w = await api.readSlot(where);
      setWord(w);
      setValue(w.value);
    } catch (e) {
      setWord(undefined);
      setReadError((e as Error).message);
    } finally {
      setReading(false);
    }
  };
  const write = (e: FormEvent) => {
    e.preventDefault();
    if (!ready || !value.trim() || busy) return;
    run(async () => {
      const out = await api.writeSlot({ ...where, value: value.trim() });
      setWord(await api.readSlot(where));
      return out;
    });
  };
  return (
    <Card
      title="Storage"
      hint="Read or write any storage slot. The contract panel and every later call see the new value."
    >
      <form className="tool-form" onSubmit={write}>
        <label className="field">
          <span className="field__k">Contract</span>
          <input
            className="input mono"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            placeholder="0x…"
            spellCheck={false}
          />
          <Picks items={picks} onPick={setAddress} />
        </label>
        <div className="tool-row">
          <label className="field">
            <span className="field__k">Slot</span>
            <input
              className="input mono"
              value={slot}
              onChange={(e) => setSlot(e.target.value)}
              placeholder="0 or 0x…"
              spellCheck={false}
            />
          </label>
          <label className="field">
            <span className="field__k">Mapping key (optional)</span>
            <input
              className="input mono"
              value={key}
              onChange={(e) => setKey(e.target.value)}
              placeholder="0x… or a number"
              spellCheck={false}
            />
          </label>
        </div>
        <span className="hint">
          With a key, the slot is a mapping's: {APP} reads keccak256(key . slot), where Solidity keeps mapping[key].
        </span>
        <button type="button" className="btn" onClick={read} disabled={!ready || reading}>
          {reading ? <Spinner /> : "Read the slot"}
        </button>
        {readError && <p className="alert">{readError}</p>}
        {word && (
          <div className="word">
            <span className="field__k">Value</span>
            <code className="hex mono">{word.value}</code>
            {word.as_address ? (
              <>
                <span className="field__k">As an address</span>
                <span>
                  <Address value={word.as_address} />
                </span>
              </>
            ) : (
              <>
                <span className="field__k">As a number</span>
                <code className="hex mono">{amount(word.number)}</code>
              </>
            )}
            <span className="field__k">Slot</span>
            <code className="hex mono dim">{word.slot}</code>
          </div>
        )}
        <label className="field">
          <span className="field__k">New value</span>
          <input
            className="input mono"
            value={value}
            onChange={(e) => setValue(e.target.value)}
            placeholder="a number, or 0x hex up to 32 bytes"
            spellCheck={false}
          />
        </label>
        <button type="submit" className="run" disabled={!ready || !value.trim() || busy}>
          {busy ? <Spinner /> : "Write the slot"}
        </button>
      </form>
      <Result outcome={outcome} />
    </Card>
  );
}

function CodeTool({ onState, after }: ToolProps) {
  const [address, setAddress] = useState("");
  const [from, setFrom] = useState("");
  const [code, setCode] = useState("");
  const { busy, outcome, run } = useTool(onState, after);
  const valid = isAddr(address) && (from.trim() === "" ? true : isAddr(from));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (valid && !busy)
      run(() =>
        api.setCode({
          address: address.trim(),
          from: from.trim() || undefined,
          code: from.trim() ? undefined : code.trim(),
        }),
      );
  };
  return (
    <Card
      title="Code"
      hint="Replace the code at an address, keeping its storage and balance: copy another contract's code, or paste runtime bytecode. Empty code removes it."
    >
      <form className="tool-form" onSubmit={submit}>
        <label className="field">
          <span className="field__k">Address</span>
          <input
            className="input mono"
            value={address}
            onChange={(e) => setAddress(e.target.value)}
            placeholder="0x…"
            spellCheck={false}
          />
        </label>
        <label className="field">
          <span className="field__k">Copy the code of</span>
          <input
            className="input mono"
            value={from}
            onChange={(e) => setFrom(e.target.value)}
            placeholder="0x… (or leave empty and paste below)"
            spellCheck={false}
          />
        </label>
        {from.trim() === "" && (
          <label className="field">
            <span className="field__k">Runtime bytecode</span>
            <textarea
              className="input mono"
              rows={3}
              value={code}
              onChange={(e) => setCode(e.target.value)}
              placeholder="0x6080…"
              spellCheck={false}
            />
          </label>
        )}
        <button type="submit" className="run" disabled={!valid || busy}>
          {busy ? <Spinner /> : "Replace the code"}
        </button>
      </form>
      <Result outcome={outcome} />
    </Card>
  );
}

/** The fork's clock as the server prints it ("2026-11-29 12:00:03 UTC") in unix seconds. */
function clockSeconds(clock?: string) {
  return clock ? Date.parse(clock.replace(" UTC", "Z").replace(" ", "T")) / 1000 : NaN;
}

/** Unix seconds as "2026-11-29 12:00", in UTC. */
function utcText(seconds: number) {
  return new Date(seconds * 1000).toISOString().slice(0, 16).replace("T", " ");
}

/** "2026-11-29 12:00" (seconds optional, "T" allowed) read as UTC; NaN when it is not a real time. */
function parseUtc(text: string) {
  const m = text.trim().match(/^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})(?::(\d{2}))?$/);
  if (!m) return NaN;
  const [y, mo, d, h, mi, s] = m.slice(1).map((v) => Number(v ?? 0));
  const t = new Date(Date.UTC(y, mo - 1, d, h, mi, s));
  const real = t.getUTCMonth() === mo - 1 && t.getUTCDate() === d && h < 24 && mi < 60 && s < 60;
  return real ? t.getTime() / 1000 : NaN;
}

/** A span of seconds in words: "2 days 3 hours", "45 minutes". */
function span(seconds: number) {
  const parts: string[] = [];
  for (const [n, unit] of [
    [86400, "day"],
    [3600, "hour"],
    [60, "minute"],
  ] as const) {
    const k = Math.floor(seconds / n);
    if (k > 0 && parts.length < 2) parts.push(`${k} ${unit}${k === 1 ? "" : "s"}`);
    seconds -= k * n;
  }
  return parts.join(" ") || "less than a minute";
}

const jumps: [string, number][] = [
  ["+1 hour", 3600],
  ["+1 day", 86400],
  ["+1 week", 7 * 86400],
  ["+30 days", 30 * 86400],
];

function ClockTool({ blocks, onState, after }: ToolProps & { blocks?: Blocks }) {
  const [count, setCount] = useState("10");
  const [gap, setGap] = useState("12");
  const [at, setAt] = useState("");
  const mining = useTool(onState, after);
  const jumping = useTool(onState, after);
  const n = parseInt(count, 10);
  const g = parseInt(gap, 10);
  const now = clockSeconds(blocks?.clock);
  const when = parseUtc(at);
  const later = when > now;
  return (
    <Card
      title="Blocks and the clock"
      hint="Mine empty blocks, or move the fork's clock to a later time. Times are UTC."
    >
      {blocks && (
        <p className="now">
          <span className="k">Now</span> block <span className="mono">{blocks.head.toLocaleString("en-US")}</span>
          <span className="dim">·</span> <span className="mono">{blocks.clock}</span>
        </p>
      )}
      <form
        className="tool-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (n > 0 && g > 0 && !mining.busy) mining.run(() => api.mine(n, g));
        }}
      >
        <div className="tool-row">
          <label className="field">
            <span className="field__k">Blocks</span>
            <input
              className="input mono"
              value={count}
              onChange={(e) => setCount(e.target.value.replace(/\D/g, ""))}
              inputMode="numeric"
            />
          </label>
          <label className="field">
            <span className="field__k">Seconds apart</span>
            <input
              className="input mono"
              value={gap}
              onChange={(e) => setGap(e.target.value.replace(/\D/g, ""))}
              inputMode="numeric"
            />
          </label>
        </div>
        <button type="submit" className="btn" disabled={!(n > 0 && g > 0) || mining.busy}>
          {mining.busy ? <Spinner /> : "Mine"}
        </button>
      </form>
      <Result outcome={mining.outcome} />
      <div className="tool-form">
        <span className="field__k">Jump the clock forward</span>
        <div className="tool-buttons">
          {jumps.map(([label, secs]) => (
            <button
              type="button"
              className="btn"
              key={label}
              disabled={!(now > 0) || jumping.busy}
              onClick={() => jumping.run(() => api.setTime(now + secs))}
            >
              {label}
            </button>
          ))}
          {jumping.busy && <Spinner />}
        </div>
      </div>
      <form
        className="tool-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (later && !jumping.busy) jumping.run(() => api.setTime(when));
        }}
      >
        <label className="field">
          <span className="field__k">Or to a time, in UTC</span>
          <span className="input-row">
            <input
              className="input mono"
              value={at}
              onChange={(e) => setAt(e.target.value)}
              placeholder={now > 0 ? utcText(now + 86400) : "2026-12-31 23:59"}
              spellCheck={false}
              autoComplete="off"
            />
            <button type="submit" className="btn" disabled={!later || jumping.busy}>
              Jump
            </button>
          </span>
          <span className="hint">
            {at.trim() === ""
              ? "Year-month-day hours:minutes, like the fork's clock above."
              : isNaN(when)
                ? "Write it as YYYY-MM-DD HH:MM."
                : !later
                  ? "That is not later than the fork's clock; it only moves forward."
                  : `${span(when - now)} after the fork's clock.`}
          </span>
        </label>
      </form>
      <Result outcome={jumping.outcome} />
    </Card>
  );
}

function StateTool({ onState, after }: ToolProps) {
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<string>();
  const file = useRef<HTMLInputElement>(null);
  const { busy, outcome, run } = useTool(onState, after);
  const save = async () => {
    setSaving(true);
    setSaveError(undefined);
    try {
      const { blob, name } = await api.saveState();
      const url = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = url;
      a.download = name;
      a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      setSaveError((e as Error).message);
    } finally {
      setSaving(false);
    }
  };
  return (
    <Card
      title="State file"
      hint="Save every account the fork has touched or changed, with code, storage and balances, and load it back later, on this fork or a new one. It is Anvil's own format: anvil --load-state reads it too."
    >
      <div className="tool-buttons">
        <button type="button" className="btn" onClick={save} disabled={saving}>
          {saving ? <Spinner /> : <Glyph name="file" />}
          Save to a file
        </button>
        <button type="button" className="btn" onClick={() => file.current?.click()} disabled={busy}>
          {busy ? <Spinner /> : <Glyph name="load" />}
          Load a file
        </button>
        <input
          ref={file}
          type="file"
          accept=".json,.gz,application/json"
          hidden
          onChange={(e) => {
            const f = e.target.files?.[0];
            e.target.value = "";
            if (f) run(() => api.loadState(f));
          }}
        />
      </div>
      {saveError && <p className="alert">{saveError}</p>}
      <Result outcome={outcome} />
    </Card>
  );
}

function BlockList(props: { fork: Fork; blocks?: Blocks; error?: string; loading: boolean; onRefresh: () => void }) {
  const { fork, blocks } = props;
  return (
    <Card
      title="Blocks on this fork"
      hint="Every transaction mined since the fork started, newest first. Empty blocks are left out."
    >
      <div className="tool-buttons">
        <button type="button" className="btn" onClick={props.onRefresh} disabled={props.loading}>
          {props.loading ? <Spinner /> : <Glyph name="refresh" />}
          Refresh
        </button>
        {blocks && (
          <span className="dim">
            from block {blocks.start.toLocaleString()} to {blocks.head.toLocaleString()}
          </span>
        )}
      </div>
      {props.error && <p className="alert">{props.error}</p>}
      {blocks && blocks.blocks.length === 0 && (
        <p className="dim">No transactions on this fork yet: run a step or send a call.</p>
      )}
      <div className="blocks">
        {blocks?.blocks.map((b) => (
          <div className="block" key={b.number}>
            <div className="block-head">
              <span>
                Block <span className="mono">{b.number.toLocaleString("en-US")}</span>
              </span>
              <span className="dim">{b.time}</span>
            </div>
            {b.txs.map((t) => (
              <div className={`btx ${t.ok ? "" : "is-hot"}`} key={t.hash}>
                <Status tone={t.ok ? "ok" : "hot"}>{t.ok ? "ok" : "reverted"}</Status>
                <span className="btx-who">
                  <span title={t.from}>{t.from_name || short(t.from)}</span> →{" "}
                  {t.to ? (
                    <span title={t.to}>{t.to_name || short(t.to)}</span>
                  ) : (
                    <span title={t.created}>new contract {t.created && short(t.created)}</span>
                  )}
                </span>
                <code className="btx-fn mono">{t.function ? t.function.split("(")[0] : t.selector || ""}</code>
                {t.value && (
                  <span>
                    {amount(t.value)} {fork.chain.native}
                  </span>
                )}
                <span className="dim">gas {t.gas.toLocaleString()}</span>
                <span className="dim mono" title={t.hash}>
                  {short(t.hash)}
                </span>
              </div>
            ))}
          </div>
        ))}
      </div>
      {blocks?.more && <p className="dim">Only the newest {blocks.scanned.toLocaleString()} blocks were read.</p>}
    </Card>
  );
}
