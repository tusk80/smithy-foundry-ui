import { useEffect, useRef, useState, type FormEvent } from "react";
import type { Entry, Info, PoolInfo, Result } from "./types";
import { Address, amount, short, Spinner, TaxBadge, ZERO } from "./bits";
import { ResultCard } from "./ResultCard";

const chips = ["buy 0.1", "sell 40%", "sell 2%", "transfer 10%", "wait 1d", "sell all", "undo", "reset"];

interface Props {
  info: Info;
  rpc: string;
  history: Entry[];
  busy: boolean;
  error?: string;
  notes: Result[];
  onRun: (line: string) => void;
  onPool: (pool: string) => void;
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
    <div className="field">
      <span className="field-label">Pools, deepest first</span>
      <ul className="pools">
        {shown.map((p) => {
          const on = p.address === current;
          const share = Math.max(1.5, ((Number(p.depth) || 0) / deepest) * 100);
          return (
            <li key={p.address}>
              <button
                type="button"
                className={`pool ${on ? "on" : ""}`}
                disabled={props.busy || on}
                onClick={() => props.onPick(p.address)}
                title={on ? `Trading in ${p.address}` : `Trade in ${p.address}`}
                aria-pressed={on}
              >
                <span className="pool-name">
                  {p.dex}
                  {p.fee && <span className="dim"> {p.fee}</span>}
                  <span className="dim"> · {p.paired}</span>
                </span>
                <span className="pool-depth">
                  {depth(p.depth)} {native}
                </span>
                <span className="pool-bar" aria-hidden="true">
                  <span style={{ width: `${share}%` }} />
                </span>
              </button>
            </li>
          );
        })}
      </ul>
      {pools.length > POOLS_SHOWN && (
        <button type="button" className="link pools-more" onClick={() => setAll(!all)}>
          {all ? "Show the deepest only" : `Show all ${pools.length} pools`}
        </button>
      )}
      <span className="hint">
        Depth is what a pool holds of the coin it pairs the token with, in {native}. Switching keeps your steps.
      </span>
    </div>
  );
}

/** The last buy's and sell's tax seen on the fork, as a quick read. */
function lastTax(history: Result[], kind: string) {
  for (let i = history.length - 1; i >= 0; i--) {
    const r = history[i];
    if (r.kind === kind && r.tax_pct !== undefined && r.ok) return r.tax_pct;
  }
  return undefined;
}

function sellBlocked(history: Result[]) {
  const last = [...history].reverse().find((r) => r.kind === "sell");
  return last ? last.reverted || (!last.ok && !last.error) : false;
}

export function Lab({ info, rpc, history: entries, busy, error, notes, onRun, onPool }: Props) {
  const pools = info.pools ?? [];
  const history = entries.filter((e) => e.lab).map((e) => e.lab!);
  const [line, setLine] = useState("");
  const bottom = useRef<HTMLDivElement>(null);
  const buyTax = lastTax(history, "buy");
  const sellTax = lastTax(history, "sell");
  const blocked = sellBlocked(history);

  useEffect(() => {
    bottom.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [entries.length, notes.length]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!line.trim() || busy) return;
    onRun(line.trim());
    setLine("");
  };

  return (
    <div className="lab">
      <aside className="card token">
        <div className="token-head">
          <h2>{info.name || "Unnamed token"}</h2>
          {info.symbol && <span className="sym">{info.symbol}</span>}
        </div>
        <Address value={info.token} explorer={info.explorer} />
        <dl>
          <dt>Chain</dt>
          <dd>{info.chain}</dd>
          <dt>Pool</dt>
          <dd>
            {info.dex}
            {info.fee && ` ${info.fee}`}, paired with {info.paired}
            <br />
            <Address value={info.pool} explorer={info.explorer} />
          </dd>
          {info.via && (
            <>
              <dt>Route</dt>
              <dd>
                {info.native} → {info.via} → {info.symbol || "token"}
              </dd>
            </>
          )}
          {info.pool_token && (
            <>
              <dt>Pool holds</dt>
              <dd>
                {amount(info.pool_token)} {info.symbol}
                <br />
                {amount(info.pool_paired)} {info.paired}
              </dd>
            </>
          )}
          {info.total_supply && (
            <>
              <dt>Supply</dt>
              <dd>{amount(info.total_supply)}</dd>
            </>
          )}
          <dt>Owner</dt>
          <dd>
            {!info.owner ? (
              <span className="dim">no owner() function</span>
            ) : info.owner === ZERO ? (
              <span className="dim">renounced (zero address)</span>
            ) : (
              <Address value={info.owner} explorer={info.explorer} />
            )}
          </dd>
          <dt>Fork</dt>
          <dd>
            block {info.block.toLocaleString()} via {rpc}
          </dd>
          <dt>Test wallet</dt>
          <dd>
            <Address value={info.wallet} />
          </dd>
        </dl>
        {pools.length > 1 && (
          <PoolList pools={pools} current={info.pool} native={info.native} busy={busy} onPick={onPool} />
        )}
        <div className="seen">
          <span className="field-label">Seen on this fork</span>
          <div className="seen-row">
            {buyTax === undefined ? (
              <span className="badge muted">buy tax ?</span>
            ) : (
              <TaxBadge pct={buyTax} label="buy" />
            )}
            {blocked ? (
              <span className="badge bad">sell blocked</span>
            ) : sellTax === undefined ? (
              <span className="badge muted">sell tax ?</span>
            ) : (
              <TaxBadge pct={sellTax} label="sell" />
            )}
          </div>
        </div>
      </aside>

      <section className="work">
        <div className="stepwrap">
          <form className="stepbar card" onSubmit={submit}>
            <div className="stepbar-row">
              <input
                className="mono"
                value={line}
                onChange={(e) => setLine(e.target.value)}
                placeholder="buy 0.1, sell 40%, wait 1d, as owner call setFee(uint256) 99, sell all"
                aria-label="Steps"
                spellCheck={false}
                autoComplete="off"
                disabled={busy}
              />
              <button type="submit" className="primary" disabled={busy || !line.trim()}>
                {busy ? <Spinner /> : "Run"}
              </button>
            </div>
            <div className="chips">
              {chips.map((c) => (
                <button type="button" key={c} className="chip" disabled={busy} onClick={() => onRun(c)}>
                  {c}
                </button>
              ))}
            </div>
          </form>
        </div>

        {error && <div className="alert">{error}</div>}

        {entries.length === 0 && notes.length === 0 && (
          <div className="empty">
            <p>No steps yet. Start with a buy, then try to sell some of it.</p>
            <p className="dim">
              Steps: <code>buy 0.1</code> · <code>sell 40%</code> · <code>sell 1000 tokens</code> ·{" "}
              <code>transfer 10%</code> · <code>wait 1h</code> · <code>as owner call pause()</code> ·{" "}
              <code>as 0xAddr call setFee(uint256) 5</code> · <code>undo</code> · <code>reset</code>
            </p>
          </div>
        )}

        <div className="timeline">
          {entries.map((e, i) =>
            e.lab ? (
              <ResultCard key={i} r={e.lab} info={info} index={i} />
            ) : e.fork ? (
              <details className="call-row tool-entry" key={i}>
                <summary>
                  <span className="n">{i + 1}</span>
                  <span className="badge hot">fork tool</span>
                  <span className="tool-label">{e.fork.label}</span>
                </summary>
                {e.fork.lines && e.fork.lines.length > 0 && (
                  <div className="tool-lines">
                    {e.fork.lines.map((l, j) => (
                      <span key={j}>{l}</span>
                    ))}
                  </div>
                )}
              </details>
            ) : (
              <div className={`call-row ${e.call!.ok ? "good" : "bad"}`} key={i}>
                <span className="n">{i + 1}</span>
                <span>
                  contract call <code>{e.call!.label}</code> on {e.call!.to_name || short(e.call!.to)}
                </span>
                <span className={`badge ${e.call!.ok ? "good" : "bad"}`}>{e.call!.ok ? "ok" : "reverted"}</span>
              </div>
            ),
          )}
          {notes.map((n, i) => (
            <div className={`note-line ${n.error ? "err" : ""}`} key={`n${i}`}>
              <code>{n.step}</code> {n.error || n.note || "done"}
            </div>
          ))}
          {busy && (
            <div className="note-line">
              <Spinner /> running on the fork…
            </div>
          )}
          <div ref={bottom} />
        </div>
      </section>
    </div>
  );
}
