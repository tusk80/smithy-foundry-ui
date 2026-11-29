import { useEffect, useRef, useState, type FormEvent } from "react";
import type { Entry, Info, Result } from "./types";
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

export function Lab({ info, rpc, history: entries, busy, error, notes, onRun }: Props) {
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
          <dd>
            {info.chain} · {info.dex}
          </dd>
          <dt>Pool</dt>
          <dd>
            <Address value={info.pair} explorer={info.explorer} />
          </dd>
          {info.pool_token && (
            <>
              <dt>Pool holds</dt>
              <dd>
                {amount(info.pool_token)} {info.symbol}
                <br />
                {amount(info.pool_native)} W{info.native}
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
