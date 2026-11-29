import type { Info, Result } from "./types";
import { amount, short, TaxBadge } from "./bits";

function status(r: Result): { text: string; cls: string } {
  if (r.reverted) return { text: "reverted", cls: "bad" };
  if (r.error) return { text: "not run", cls: "muted" };
  if (!r.ok) return { text: "failed", cls: "bad" };
  return { text: "ok", cls: "good" };
}

/** Units going in and out of a step, by kind. */
function units(r: Result, info: Info): [string, string] {
  const sym = r.symbol || info.symbol || "tokens";
  if (r.kind === "buy") return [info.native, sym];
  if (r.kind === "transfer") return [sym, sym];
  return [sym, info.native];
}

export function ResultCard({ r, info, index }: { r: Result; info: Info; index: number }) {
  const st = status(r);
  const [inUnit, outUnit] = units(r, info);
  const trade = r.kind === "buy" || r.kind === "sell" || r.kind === "transfer";
  return (
    <article className={`result ${st.cls}`}>
      <header>
        <span className="n">{index + 1}</span>
        <code className="step">{r.step}</code>
        <span className={`badge ${st.cls}`}>{st.text}</span>
        {trade && <TaxBadge pct={r.tax_pct} label="tax" />}
      </header>

      {trade && r.paid && (
        <div className="flow">
          <div>
            <span className="k">
              {r.reverted ? "Tried" : r.kind === "buy" ? "Paid" : r.kind === "transfer" ? "Sent" : "Sold"}
            </span>
            <span className="v">
              {amount(r.paid)} <small>{inUnit}</small>
            </span>
          </div>
          <span className="arrow">→</span>
          <div>
            <span className="k">{r.kind === "transfer" ? "Arrived" : "Received"}</span>
            <span className="v">
              {r.got ? (
                <>
                  {amount(r.got)} <small>{outUnit}</small>
                </>
              ) : (
                "—"
              )}
            </span>
          </div>
          {r.expected && (
            <div>
              <span className="k">{r.kind === "transfer" ? "Should arrive" : "Pool quote"}</span>
              <span className="v dim">
                {amount(r.expected)} <small>{outUnit}</small>
              </span>
            </div>
          )}
        </div>
      )}

      {r.why && (
        <div className="why">
          <strong>Reverted</strong> {r.why}
        </div>
      )}
      {r.error && <div className="note err">{r.error}</div>}
      {r.note && <div className="note">{r.note}</div>}

      {r.moves && r.moves.length > 0 && (
        <div className="moves">
          <span className="k">Token transfers in this transaction</span>
          {r.moves.map((m, i) => (
            <div className="move" key={i}>
              <span className="amt">{amount(m.amount)}</span>
              <span title={m.from_addr}>{m.from === m.from_addr ? short(m.from) : m.from}</span>
              <span className="arrow">→</span>
              <span title={m.to_addr}>{m.to === m.to_addr ? short(m.to) : m.to}</span>
            </div>
          ))}
        </div>
      )}

      <footer>
        <span>
          Holding <b>{amount(r.held)}</b> {r.symbol || info.symbol}
          {r.worth && (
            <>
              {" "}
              (worth {r.worth} {info.native})
            </>
          )}
        </span>
        {r.gas ? <span>gas {r.gas.toLocaleString()}</span> : null}
        {r.tx && <span title={r.tx}>tx {short(r.tx)}</span>}
        <span>{r.clock}</span>
      </footer>
    </article>
  );
}
