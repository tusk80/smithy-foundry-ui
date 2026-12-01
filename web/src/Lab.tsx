import { Collapsible } from "@base-ui/react/collapsible";
import clsx from "clsx";
import { useEffect, useRef, useState, type CSSProperties, type FormEvent, type ReactNode } from "react";
import type { Chain, Entry, Info, PoolInfo, Result } from "./types";
import { Address, amount, chainK9Report, Glyph, K9Card, Spinner, taxTone, ZERO } from "./bits";
import { APP } from "./name";
import { STAGGER_MS, Steps } from "./Steps";

const chips = ["buy 0.1", "sell 40%", "sell 2%", "transfer 10%", "wait 1d", "sell all"];

interface Props {
  info: Info;
  history: Entry[];
  busy: boolean;
  error?: string;
  notes: Result[];
  onRun: (line: string) => void;
  onPool: (pool: string) => void;
}

/**
 * The trade lab: the token's facts in one strip, the step line, the verdict and the steps. Steps
 * that land while the page is open pop in, and a sale that reverts strikes through "Sell".
 */
export function Lab({ info, history: entries, busy, error, notes, onRun, onPool }: Props) {
  // Which entries are new in this render: those from `base` on landed since the last one.
  const mounted = useRef(false);
  const seen = useRef(entries.length);
  const base = seen.current;
  useEffect(() => {
    mounted.current = true;
    seen.current = entries.length;
  });
  const live = mounted.current;
  const trades = entries.flatMap((e) => (e.lab ? [e.lab] : []));
  let lastSell = -1;
  entries.forEach((e, i) => {
    if (e.lab?.kind === "sell") lastSell = i;
  });
  const hit = live && lastSell >= base ? (lastSell - base) * STAGGER_MS : 0;

  return (
    <>
      <div className="band">
        <Facts info={info} busy={busy} onPool={onPool} />
      </div>
      <div className="main">
        <StepLine busy={busy} error={error} notes={notes} onRun={onRun} />
        <Verdict history={trades} symbol={info.symbol || "the token"} hit={hit} />
        <ChainK9 info={info} />
        <Steps entries={entries} info={info} busy={busy} base={base} live={live} />
      </div>
    </>
  );
}

/** ChainK9 runs every check the lab can and more in one scan; its report is a click away. */
function ChainK9({ info }: { info: Info }) {
  const href = chainK9Report(info.chain_id, info.token);
  if (!href) return null;
  const sym = info.symbol || "this token";
  return (
    <div className="k9-lab">
      <K9Card href={href} title={`Run every trap check on ${sym} at once`} cta="Scan on ChainK9">
        ChainK9 buys and sells {sym} on a fork, waits and sells again, tries the owner's powers, and checks who can pull
        the liquidity: dozens of checks in one scan.
      </K9Card>
    </div>
  );
}

/** The token, in one strip: what it is, where it trades, who owns it. */
function Facts({ info, busy, onPool }: { info: Info; busy: boolean; onPool: (p: string) => void }) {
  const pools = info.pools ?? [];
  return (
    <Collapsible.Root>
      <dl className="facts" aria-label="Token">
        <div className="fact fact--token">
          <dt>Token</dt>
          <dd>
            <span className="fact__name">
              {info.name || "Unnamed token"}
              {info.symbol && info.symbol !== info.name && <span className="fact__sym">{info.symbol}</span>}
            </span>
            <Address value={info.token} explorer={info.explorer} full />
          </dd>
        </div>
        <div className="fact">
          <dt>Pool</dt>
          <dd>
            <span>
              {info.dex}
              {info.fee && ` ${info.fee}`} · {info.paired}{" "}
              {pools.length > 1 ? (
                <Collapsible.Trigger className="linkbtn">
                  the deepest of {pools.length}
                  <Glyph name="chev" />
                </Collapsible.Trigger>
              ) : (
                <span className="dim">· the only pool</span>
              )}
            </span>
            {info.pool_token && (
              <span className="fact__sub mono">
                <span className="nw">
                  <span className="dim">holds</span> {amount(info.pool_token)}{" "}
                  <span className="dim">{info.symbol}</span>
                </span>{" "}
                <span className="nw">
                  + {amount(info.pool_paired)} <span className="dim">{info.paired}</span>
                </span>
              </span>
            )}
            {info.via && (
              <span className="fact__sub">
                route {info.native} → {info.via} → {info.symbol || "token"}
              </span>
            )}
          </dd>
        </div>
        <div className="fact">
          <dt>Owner</dt>
          <dd>
            {!info.owner ? (
              <span className="dim">no owner() function</span>
            ) : info.owner === ZERO ? (
              <span>
                renounced <span className="dim mono">0x0000…0000</span>
              </span>
            ) : (
              <Address value={info.owner} explorer={info.explorer} />
            )}
            {info.total_supply && (
              <span className="fact__sub">
                supply <span className="mono">{amount(info.total_supply)}</span>
              </span>
            )}
          </dd>
        </div>
      </dl>
      {pools.length > 1 && (
        <Collapsible.Panel className="pools-panel">
          <PoolList pools={pools} current={info.pool} native={info.native} busy={busy} onPick={onPool} />
        </Collapsible.Panel>
      )}
    </Collapsible.Root>
  );
}

/** A pool's depth, rounded for a list: "14,448", "3.14", "0.0021". */
function depth(v: string) {
  const n = Number(v);
  if (!isFinite(n)) return v;
  const digits = n >= 100 ? 0 : n >= 1 ? 2 : 4;
  return n.toLocaleString("en-US", { maximumFractionDigits: digits });
}

/** How many pools the list shows before "show all": the deepest few, plus the one in use. */
const POOLS_SHOWN = 4;

/**
 * The token's pools, deepest first, each with a bar for its depth next to the deepest one's, so
 * a thin pool looks thin. Clicking one trades there from the next step on.
 */
function PoolList(props: {
  pools: PoolInfo[];
  current: string;
  native: string;
  busy: boolean;
  onPick: (a: string) => void;
}) {
  const { pools, current, native } = props;
  const [all, setAll] = useState(false);
  const deepest = Math.max(...pools.map((p) => Number(p.depth) || 0)) || 1;
  const shown = all ? pools : pools.filter((p, i) => i < POOLS_SHOWN || p.address === current);
  return (
    <div className="pools-wrap">
      <ul className="pools">
        {shown.map((p) => {
          const on = p.address === current;
          const share = Math.max(1.5, ((Number(p.depth) || 0) / deepest) * 100);
          return (
            <li key={p.address}>
              <button
                type="button"
                className={clsx("pool", on && "on")}
                disabled={props.busy || on}
                onClick={() => props.onPick(p.address)}
                title={on ? `Trading in ${p.address}` : `Trade in ${p.address}`}
                aria-pressed={on}
              >
                <span className="pool__name">
                  {p.dex}
                  {p.fee && <span className="dim"> {p.fee}</span>}
                  <span className="dim"> · {p.paired}</span>
                  {on && <span className="tag">trading here</span>}
                </span>
                <span className="pool__depth mono">
                  {depth(p.depth)} <span className="dim">{native}</span>
                </span>
                <span className="pool__bar" aria-hidden="true">
                  <span style={{ width: `${share}%` }} />
                </span>
              </button>
            </li>
          );
        })}
      </ul>
      <p className="pools__foot">
        <span>
          Depth is what a pool holds of the coin it pairs the token with, in {native}. Switching keeps your steps.
        </span>
        {pools.length > POOLS_SHOWN && (
          <button type="button" className="linkbtn" onClick={() => setAll(!all)}>
            {all ? "Show the deepest only" : `Show all ${pools.length} pools`}
          </button>
        )}
      </p>
    </div>
  );
}

/** The step line: free text, Enter runs it. Quick steps run in a click. */
function StepLine(props: { busy: boolean; error?: string; notes: Result[]; onRun: (line: string) => void }) {
  const { busy, onRun } = props;
  const [line, setLine] = useState("");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!line.trim() || busy) return;
    onRun(line.trim());
    setLine("");
  };
  return (
    <form className="line" onSubmit={submit}>
      <div className="line__box">
        <label htmlFor="step" className="k">
          Step
        </label>
        <input
          id="step"
          className="line__input mono"
          value={line}
          onChange={(e) => setLine(e.target.value)}
          placeholder="buy 0.1, sell 40%, wait 1d, sell all"
          spellCheck={false}
          autoComplete="off"
        />
        <button type="submit" className="run" disabled={busy || !line.trim()}>
          {busy ? <Spinner /> : "Run"}
          {!busy && <Glyph name="enter" />}
        </button>
      </div>
      <div className="chips" role="group" aria-labelledby="quick-k">
        <span className="chips__k" id="quick-k">
          Quick steps
        </span>
        {chips.map((c) => (
          <button key={c} type="button" className="chip mono" disabled={busy} onClick={() => onRun(c)}>
            {c}
          </button>
        ))}
      </div>
      {props.notes.map((n, i) => (
        <p className={clsx("line__note", n.error && "is-err")} role="status" key={i}>
          <code className="mono">{n.step}</code> {n.error || n.note || "done"}
        </p>
      ))}
      {props.error && (
        <p className="alert" role="alert">
          {props.error}
        </p>
      )}
    </form>
  );
}

/** The latest run of a kind of step, leaving out ones that could not run at all. */
function latest(history: Result[], kind: string) {
  for (let i = history.length - 1; i >= 0; i--) {
    if (history[i].kind === kind && !history[i].error) return history[i];
  }
  return undefined;
}

type WordState = "wait" | "ok" | "warn" | "struck";

function stateOf(r?: Result): WordState {
  if (!r) return "wait";
  if (r.reverted || !r.ok) return "struck";
  return r.tax_pct !== undefined && taxTone(r.tax_pct) !== "ok" ? "warn" : "ok";
}

const pct = (r?: Result) => (r?.tax_pct !== undefined ? `${r.tax_pct.toFixed(2)}%` : "");

/** What the word's status line says. `long` is left out on narrow screens. */
function statusLine(kind: string, r?: Result): { text: string; long?: string } {
  const s = stateOf(r);
  if (!r) return { text: "not tried yet" };
  if (s === "struck")
    return { text: r.reverted ? "reverted" : "failed", long: r.reverted ? undefined : ": nothing arrived" };
  if (r.tax_pct === undefined) return { text: "went through" };
  if (kind === "transfer")
    return r.tax_pct === 0 ? { text: "0.00% tax", long: ", arrived whole" } : { text: `${pct(r)} taken on the way` };
  return { text: `${pct(r)} tax` };
}

/** The sentence under the verdict: what the steps so far add up to. */
function sentence(buy: Result | undefined, sell: Result | undefined, transfer: Result | undefined, sym: string) {
  const [b, s, t] = [stateOf(buy), stateOf(sell), stateOf(transfer)];
  if (s === "struck" && t === "struck")
    return { lead: "Locked.", hot: true, text: `${sym} can be bought but neither sold nor moved to another wallet.` };
  if (s === "struck" && t === "ok")
    return {
      lead: "Honeypot.",
      hot: true,
      text: `You can buy ${sym} and pass it to another wallet, but selling it fails.`,
    };
  if (s === "struck")
    return { lead: "Selling fails.", hot: true, text: "Try a transfer to see whether only selling is blocked." };
  if (b === "struck")
    return {
      lead: "Buying fails.",
      hot: true,
      text: "The buy did not go through on this fork; its reason is in the steps below.",
    };
  if (s === "warn") return { lead: "Heavy sell tax.", hot: true, text: `Each sale loses ${pct(sell)} on this fork.` };
  if (b === "warn") return { lead: "Heavy buy tax.", hot: true, text: `Each buy loses ${pct(buy)} on this fork.` };
  if (s === "ok")
    return {
      lead: "No trap seen so far.",
      hot: false,
      text: `Buying and selling work here${buy ? `: ${pct(buy) || "no"} tax to buy, ${pct(sell) || "no"} to sell` : ""}. Try wait 1d, then sell again, to catch traps that wait.`,
    };
  if (b === "ok") return { lead: "Bought.", hot: false, text: "Now try to sell some of it." };
  return { text: "Run a buy, then try to sell some of it. A transfer shows whether only selling is blocked." };
}

/**
 * The verdict is three words, each with a plain status line under it. A word stays outlined
 * until its step runs. When a sale reverts, a bar of hot metal heats in across Sell and the word
 * takes one jolt, like metal hit on the anvil. `hit` delays that until the sale's row lands.
 */
function Verdict({ history, symbol, hit }: { history: Result[]; symbol: string; hit: number }) {
  const buy = latest(history, "buy");
  const sell = latest(history, "sell");
  const transfer = latest(history, "transfer");
  const line = sentence(buy, sell, transfer, symbol);
  return (
    <section className="verdict" aria-labelledby="verdict-k">
      <h2 className="k verdict__k" id="verdict-k">
        Verdict on this fork
      </h2>
      <div className="verbs" aria-live="polite">
        <Word word="Buy" kind="buy" r={buy} hit={hit} />
        <span className="verbs__dot" aria-hidden="true">
          ·
        </span>
        <Word word="Sell" kind="sell" r={sell} hit={hit} />
        <span className="verbs__dot" aria-hidden="true">
          ·
        </span>
        <Word word="Transfer" kind="transfer" r={transfer} hit={hit} />
      </div>
      <p className="verdict__line">
        {line.lead && <strong className={clsx(line.hot && "is-hot")}>{line.lead}</strong>} {line.text}
      </p>
    </section>
  );
}

function Word({ word, kind, r, hit: hitNow }: { word: string; kind: string; r?: Result; hit: number }) {
  const state = stateOf(r);
  const struck = state === "struck";
  // A word already struck when the page opened is shown struck, without the jolt.
  const still = useRef(struck);
  const hit = useRef(hitNow);
  const wasStruck = useRef(struck);
  if (struck && !wasStruck.current) hit.current = hitNow;
  useEffect(() => {
    if (!struck) still.current = false;
    wasStruck.current = struck;
  }, [struck]);
  const line = statusLine(kind, r);
  const tone = state === "struck" ? "is-hot" : state === "warn" ? "is-warn" : state === "ok" ? "is-ok" : "is-wait";
  const icon: ReactNode =
    state === "wait" ? null : <Glyph name={state === "struck" ? "no" : state === "warn" ? "warn" : "check"} />;
  return (
    <div
      className={clsx("verb", `verb--${state}`, struck && still.current && "is-still")}
      style={{ "--hit": `${hit.current}ms` } as CSSProperties}
    >
      <span className="verb__w">
        {struck && <span className="sr">Can't </span>}
        {word}
        <span className="strike" aria-hidden="true" />
      </span>
      <span className={clsx("verb__s mono", tone)}>
        {icon}
        <span>
          {line.text}
          {line.long && <span className="long">{line.long}</span>}
        </span>
      </span>
    </div>
  );
}

/** "a, b or c" */
function or(list: string[]) {
  return list.length < 2 ? list.join("") : `${list.slice(0, -1).join(", ")} or ${list[list.length - 1]}`;
}

/** Before a token is open: paste one to trade it. */
export function LabStart(props: { busy: boolean; error?: string; chain: Chain; onOpen: (token: string) => void }) {
  const { chain } = props;
  const [token, setToken] = useState("");
  const dexes = chain.dexes ?? [];
  if (dexes.length === 0) {
    return (
      <div className="start">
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
    <form className="start" onSubmit={submit}>
      <h1>Trade a token</h1>
      <p className="lead">
        Paste a token that trades on {or(dexes.map((d) => d.name))} against{" "}
        {or([`W${chain.native}`, ...(chain.stables ?? []).map((s) => s.symbol)])}. {APP} trades in its deepest pool, and
        you get a test wallet that can buy, sell, wait and call the owner's functions, all on this fork.
      </p>
      <div className="line__box">
        <label htmlFor="lab-token" className="k">
          Token
        </label>
        <input
          id="lab-token"
          className="line__input mono"
          value={token}
          onChange={(e) => setToken(e.target.value)}
          placeholder="0x…"
          spellCheck={false}
          autoComplete="off"
        />
        <button type="submit" className="run" disabled={!valid || props.busy}>
          {props.busy ? <Spinner /> : "Open"}
          {!props.busy && <Glyph name="enter" />}
        </button>
      </div>
      {props.error && (
        <p className="alert" role="alert">
          {props.error}
        </p>
      )}
    </form>
  );
}
