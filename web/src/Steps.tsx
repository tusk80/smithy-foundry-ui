import { Collapsible } from "@base-ui/react/collapsible";
import clsx from "clsx";
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react";
import type { Entry, Info, Result } from "./types";
import { Address, amount, Glyph, Pop, short, Spinner, Status, taxTone, type Tone } from "./bits";
import { TxView } from "./TxView";

/** The gap between steps that land together, so a run reads one step at a time. */
export const STAGGER_MS = 140;

const TRADES = new Set(["buy", "sell", "transfer"]);

export function status(r: Result): { tone: Tone; text: string } {
  if (r.reverted) return { tone: "hot", text: "reverted" };
  if (r.error) return { tone: "muted", text: "not run" };
  if (!r.ok) return { tone: "hot", text: "failed" };
  return { tone: "ok", text: "ok" };
}

/**
 * The fork's history, oldest first: the lab's steps, contract calls and fork tools. Steps that
 * land after the page opened pop in, one after another when several land at once.
 */
export function Steps(props: { entries: Entry[]; info: Info; busy: boolean; base: number; live: boolean }) {
  const { entries, info, busy } = props;
  const end = useRef<HTMLLIElement>(null);
  useEffect(() => {
    if (busy || entries.length) end.current?.scrollIntoView({ behavior: "smooth", block: "nearest" });
  }, [entries.length, busy]);

  return (
    <section className="steps" aria-labelledby="steps-k">
      <div className="steps__h">
        <h2 className="k" id="steps-k">
          Steps on this fork
        </h2>
        <span className="steps__wallet">
          test wallet <Address value={info.wallet} />
        </span>
      </div>
      {entries.length === 0 && !busy ? (
        <div className="steps__empty">
          <p>No steps yet. Start with a buy, then try to sell some of it.</p>
          <p className="dim">
            Steps: <code>buy 0.1</code> · <code>sell 40%</code> · <code>sell 1000 tokens</code> ·{" "}
            <code>transfer 10%</code> · <code>wait 1h</code> · <code>as owner call pause()</code> ·{" "}
            <code>as 0xAddr call setFee(uint256) 5</code> · <code>undo</code> · <code>reset</code>
          </p>
        </div>
      ) : (
        <ol className="steps__list">
          {entries.map((e, i) => (
            <Row
              key={`${i}:${e.kind}:${e.lab?.tx ?? e.lab?.step ?? e.call?.tx ?? e.fork?.label ?? ""}`}
              e={e}
              n={i + 1}
              info={info}
              lag={props.live && i >= props.base ? i - props.base : -1}
            />
          ))}
          {busy && (
            <li className="step step--wait" ref={end}>
              <div className="step__row step__row--note">
                <span className="step__n mono">{String(entries.length + 1).padStart(2, "0")}</span>
                <span className="step__note-text">
                  <Spinner /> running on the fork…
                </span>
              </div>
            </li>
          )}
          {!busy && <li className="steps__end" ref={end} aria-hidden="true" />}
        </ol>
      )}
    </section>
  );
}

/**
 * One entry. `lag` is how many steps landed before it in the same run, or -1 when it was already
 * there when the list opened. It is read once, when the row mounts.
 */
function Row({ e, n, info, lag: lagNow }: { e: Entry; n: number; info: Info; lag: number }) {
  const [lag] = useState(lagNow);
  const fresh = lag >= 0;
  const style = fresh ? ({ "--lag": `${lag * STAGGER_MS}ms` } as CSSProperties) : undefined;
  const num = <span className="step__n mono">{String(n).padStart(2, "0")}</span>;

  if (e.lab && TRADES.has(e.lab.kind)) return <TradeRow r={e.lab} num={num} info={info} fresh={fresh} style={style} />;

  if (e.lab) {
    const r = e.lab;
    const st = status(r);
    return (
      <Shell
        hot={st.tone === "hot"}
        style={style}
        fresh={fresh}
        why={<Why r={r} />}
        detail={<Holding r={r} info={info} />}
      >
        {num}
        <span className="step__line mono" title={r.step}>
          {r.step}
        </span>
        <Status tone={st.tone}>{st.text}</Status>
        <span className="step__note-text">{r.kind === "wait" && r.ok ? `the clock is now ${r.clock}` : r.note}</span>
      </Shell>
    );
  }

  if (e.call) {
    const c = e.call;
    return (
      <Shell hot={!c.ok} style={style} fresh={fresh} detail={<TxView r={c} />}>
        {num}
        <span className="step__line mono" title={c.label}>
          {c.label}
        </span>
        <Status tone={c.ok ? "ok" : "hot"}>{c.ok ? "sent" : c.reverted ? "reverted" : "not sent"}</Status>
        <span className="step__note-text">
          contract call on {c.to_name || short(c.to)}, as {c.from_name || short(c.from)}
        </span>
      </Shell>
    );
  }

  const f = e.fork!;
  return (
    <Shell
      style={style}
      fresh={fresh}
      detail={
        f.lines?.length ? (
          <div className="tool-lines mono">
            {f.lines.map((l, j) => (
              <span key={j}>{l}</span>
            ))}
          </div>
        ) : undefined
      }
    >
      {num}
      <span className="step__line" title={f.label}>
        {f.label}
      </span>
      <span className="tag">fork tool</span>
      <span className="step__note-text" />
    </Shell>
  );
}

/** A row, why it failed (shown without a click) and, behind its chevron, its details. */
function Shell(props: {
  hot?: boolean;
  fresh: boolean;
  style?: CSSProperties;
  why?: ReactNode;
  detail?: ReactNode;
  trade?: boolean;
  children: ReactNode;
}) {
  return (
    <Collapsible.Root
      render={<li />}
      className={clsx("step", props.hot && "step--hot", props.fresh && "is-fresh")}
      style={props.style}
    >
      <div className={clsx("step__row", props.trade ? "step__row--trade" : "step__row--note")}>
        {props.children}
        {props.detail ? (
          <Collapsible.Trigger className="tog" aria-label="Details">
            <Glyph name="chev" />
          </Collapsible.Trigger>
        ) : (
          <span />
        )}
      </div>
      {props.why}
      {props.detail && <Collapsible.Panel className="detail">{props.detail}</Collapsible.Panel>}
    </Collapsible.Root>
  );
}

/** Why a step reverted or did not run, shown under it without a click. */
function Why({ r, note }: { r: Result; note?: boolean }) {
  const explain = note && status(r).tone === "hot" && r.note;
  if (!r.why && !r.error && !explain) return null;
  return (
    <div className="why">
      {r.why && (
        <p className="why__msg">
          <span className="why__k">Reverted</span>
          <code className="mono">{r.why}</code>
        </p>
      )}
      {r.error && <p className="why__msg">{r.error}</p>}
      {explain && (
        <p className="why__note">
          <span className="why__by">Smithy:</span> {r.note}
        </p>
      )}
    </div>
  );
}

/** Units going in and out of a step, by kind. */
function units(r: Result, info: Info): [string, string] {
  const sym = r.symbol || info.symbol || "tokens";
  if (r.kind === "buy") return [info.native, sym];
  if (r.kind === "transfer") return [sym, sym];
  return [sym, info.native];
}

const IN_LABEL: Record<string, [string, string]> = {
  buy: ["Paid", "Tried to pay"],
  sell: ["Sold", "Tried to sell"],
  transfer: ["Sent", "Tried to send"],
};

const NO_TAX: Record<string, string> = { buy: "no buy", sell: "no sale", transfer: "not sent" };

function TradeRow(props: { r: Result; num: ReactNode; info: Info; fresh: boolean; style?: CSSProperties }) {
  const { r, info, fresh } = props;
  const st = status(r);
  const hot = st.tone === "hot";
  const [inUnit, outUnit] = units(r, info);
  const arrivedNote = r.kind === "transfer" && r.note?.startsWith("sent to a fresh wallet") ? " at a fresh wallet" : "";
  const got = r.got ?? (hot ? "0" : undefined);
  return (
    <Shell
      hot={hot}
      fresh={fresh}
      style={props.style}
      trade
      why={<Why r={r} note />}
      detail={<TradeDetail r={r} info={info} outUnit={outUnit} />}
    >
      {props.num}
      <span className="step__line mono" title={r.step}>
        {r.step}
      </span>
      <Status tone={st.tone}>{st.text}</Status>

      <span className="amt amt--in">
        <span className="amt__k">{IN_LABEL[r.kind][hot ? 1 : 0]}</span>
        <span className="amt__v">
          {r.paid ? <Pop value={amount(r.paid)} fresh={fresh} /> : <span className="mono dim">–</span>}
          <span className="amt__u">{inUnit}</span>
        </span>
      </span>

      <Rail broken={hot || !!r.error} via={r.kind !== "transfer"} done={!r.error} />

      <span className={clsx("amt amt--out", hot && "is-hot")}>
        <span className="amt__k">
          {r.kind === "transfer" ? "Arrived" : "Received"}
          {arrivedNote && <span className="amt__note">{arrivedNote}</span>}
        </span>
        <span className="amt__v">
          {got !== undefined ? <Pop value={amount(got)} fresh={fresh} /> : <span className="mono dim">–</span>}
          <span className="amt__u">{outUnit}</span>
        </span>
      </span>

      <span className={clsx("tax", r.tax_pct !== undefined && `tax--${taxTone(r.tax_pct)}`, hot && "tax--hot")}>
        <span className="amt__k">tax</span>
        <span className="tax__v">
          {r.tax_pct !== undefined && !hot ? (
            <span className="mono">{r.tax_pct.toFixed(2)}%</span>
          ) : hot ? (
            NO_TAX[r.kind]
          ) : (
            "–"
          )}
        </span>
      </span>
    </Shell>
  );
}

function TradeDetail({ r, info, outUnit }: { r: Result; info: Info; outUnit: string }) {
  return (
    <>
      {r.expected && (
        <p>
          {r.kind === "transfer" ? "Should arrive" : "Pool quote"}: <span className="mono">{amount(r.expected)}</span>{" "}
          {outUnit}
          {r.got && r.got === r.expected && <span className="dim">, the same</span>}
        </p>
      )}
      {r.note && status(r).tone !== "hot" && <p>{r.note}</p>}
      {r.moves && r.moves.length > 0 && (
        <div className="moves">
          <span className="k">Token transfers in this transaction</span>
          {r.moves.map((m, i) => (
            <div className="move" key={i}>
              <span className="mono move__amt">{amount(m.amount)}</span>
              <span title={m.from_addr}>{m.from === m.from_addr ? short(m.from) : m.from}</span>
              <span className="dim">→</span>
              <span title={m.to_addr}>{m.to === m.to_addr ? short(m.to) : m.to}</span>
            </div>
          ))}
        </div>
      )}
      <Holding r={r} info={info} />
    </>
  );
}

/** What the wallet holds after a step, and the transaction's facts. */
function Holding({ r, info }: { r: Result; info: Info }) {
  return (
    <p className="facts-line">
      <span>
        Holding <span className="mono">{amount(r.held)}</span> {r.symbol || info.symbol}
        {r.worth && (
          <>
            {" "}
            (worth <span className="mono">{r.worth}</span> {info.native})
          </>
        )}
      </span>
      {r.gas ? <span>gas {r.gas.toLocaleString()}</span> : null}
      {r.tx && <span title={r.tx}>tx {short(r.tx)}</span>}
      <span>{r.clock}</span>
    </p>
  );
}

/**
 * The path tokens travel in one step, from where they leave to where they arrive. A diamond marks
 * the pool. When a step reverts the line breaks short of the pool, and the break holds an ember.
 */
function Rail({ broken, via, done }: { broken: boolean; via: boolean; done: boolean }) {
  return (
    <span className={clsx("rail", broken ? "rail--broken" : "rail--whole", done && "is-done")} aria-hidden="true">
      <span className="rail__track" />
      <span className="rail__fill" />
      <span className="rail__end rail__end--from" />
      {via && (
        <>
          <span className="rail__pool" />
          <span className="rail__pool-k">pool</span>
        </>
      )}
      <span className="rail__end rail__end--to" />
      {broken && done && <span className="rail__ember" />}
    </span>
  );
}
