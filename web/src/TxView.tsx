import type { Frame, TxResult } from "./types";
import { amount, Glyph, short, Status } from "./bits";
import { inline, ValueList } from "./Values";

function who(addr: string, name?: string) {
  if (!name) return short(addr);
  return name.includes("0x") ? name : `${name} (${short(addr)})`;
}

/** Everything one transaction on the fork did. */
export function TxView({ r }: { r: TxResult }) {
  return (
    <div className="tx">
      <div className="tx__head">
        <Status tone={r.ok ? "ok" : "hot"}>{r.ok ? "sent" : r.reverted ? "reverted" : "not sent"}</Status>
        <span>
          as {who(r.from, r.from_name)}
          {r.value && <> with {r.value}</>}
        </span>
        {r.gas ? <span className="dim">gas {r.gas.toLocaleString()}</span> : null}
        {r.tx && (
          <span className="dim" title={r.tx}>
            tx {short(r.tx)}
          </span>
        )}
      </div>
      {r.reason && (
        <div className="why why--flat">
          <p className="why__msg">
            <span className="why__k">Reverted</span>
            <code className="mono">{r.reason}</code>
          </p>
        </div>
      )}
      {r.error && <p className="alert">{r.error}</p>}
      {r.outputs && r.outputs.length > 0 && (
        <Section title="Returned" open>
          <ValueList values={r.outputs} />
        </Section>
      )}
      {r.tokens.length > 0 && (
        <Section title={`Token balance changes (${r.tokens.length})`} open>
          <table className="grid">
            <tbody>
              {r.tokens.map((t, i) => (
                <tr key={i}>
                  <td title={t.holder}>{who(t.holder, t.name)}</td>
                  <td className={`num mono ${t.delta.startsWith("-") ? "neg" : "pos"}`}>{signedAmount(t.delta)}</td>
                  <td className="sym-cell" title={t.token}>
                    {t.symbol || short(t.token)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Section>
      )}
      {r.coins.length > 0 && (
        <Section title={`Coin balance changes (${r.coins.length})`}>
          <table className="grid">
            <tbody>
              {r.coins.map((c, i) => (
                <tr key={i}>
                  <td title={c.address}>{who(c.address, c.name)}</td>
                  <td className={`num mono ${c.delta.startsWith("-") ? "neg" : "pos"}`}>{signedAmount(c.delta)}</td>
                  <td className="dim mono">
                    {c.before} → {c.after}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Section>
      )}
      <Section title={`Events (${r.events.length})`} open={r.events.length > 0 && r.events.length <= 6}>
        {r.events.length === 0 ? (
          <span className="dim">none</span>
        ) : (
          <ol className="events">
            {r.events.map((e, i) => (
              <li key={i}>
                <span className="dim">{who(e.address, e.address_name)}</span>{" "}
                {e.name ? (
                  <code className="mono">
                    {e.name}({inline(e.args)})
                  </code>
                ) : (
                  <code className="dim mono">unknown event {e.topics?.[0] ? short(e.topics[0]) : ""}</code>
                )}
              </li>
            ))}
          </ol>
        )}
      </Section>
      {r.storage.length > 0 && (
        <Section title={`Storage writes (${r.storage.length})`}>
          <table className="grid mono small">
            <thead>
              <tr>
                <th>Contract</th>
                <th>Slot</th>
                <th>Before → after</th>
              </tr>
            </thead>
            <tbody>
              {r.storage.map((s, i) => (
                <tr key={i}>
                  <td title={s.address}>{s.name || short(s.address)}</td>
                  <td title={s.slot}>{shortWord(s.slot)}</td>
                  <td>
                    {shortWord(s.before)} → {shortWord(s.after)}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Section>
      )}
      {r.trace && (
        <Section title="Call tree" open={!r.ok}>
          <div className="trace mono">
            <FrameView f={r.trace} depth={0} />
          </div>
        </Section>
      )}
      {r.notes?.map((n, i) => (
        <p className="tx__note" key={i}>
          {n}
        </p>
      ))}
    </div>
  );
}

/** "+1234.5" -> "+1,234.5", keeping the sign. */
function signedAmount(d: string) {
  const sign = /^[+-]/.test(d) ? d[0] : "";
  return sign + amount(d.replace(/^[+-]/, ""));
}

/** A 32-byte word with its leading zeros cut: 0x…01f4. */
function shortWord(w: string) {
  const body = w.replace(/^0x0*/, "");
  if (body === "") return "0";
  return body.length > 16 ? `0x${body.slice(0, 8)}…${body.slice(-6)}` : `0x${body}`;
}

function Section({ title, open, children }: { title: string; open?: boolean; children: React.ReactNode }) {
  return (
    <details className="sec" open={open}>
      <summary>
        <span>{title}</span>
        <span className="tog" aria-hidden="true">
          <Glyph name="chev" />
        </span>
      </summary>
      <div className="sec-body">{children}</div>
    </details>
  );
}

function FrameView({ f, depth }: { f: Frame; depth: number }) {
  const failed = !!f.error;
  const head = (
    <span className={`frame ${failed ? "bad" : ""}`}>
      <span className="ftype">{f.type}</span> <span title={f.to}>{f.to_name || short(f.to)}</span>.<b>{f.function}</b>
      {f.guessed && (
        <span className="dim" title="named by a signature database">
          *
        </span>
      )}
      (<span className="fargs">{inline(f.args)}</span>){f.value && <span className="dim"> value {f.value}</span>}
      {f.outputs && f.outputs.length > 0 && <span className="dim"> → {inline(f.outputs)}</span>}
      {failed && <span className="ferr"> ✗ {f.reason || f.error}</span>}
      <span className="dim fgas"> {f.gas.toLocaleString()} gas</span>
    </span>
  );
  if (!f.calls || f.calls.length === 0) return <div className="frow">{head}</div>;
  return (
    <details className="frow" open={depth < 2 || failed}>
      <summary>{head}</summary>
      <div className="fkids">
        {f.calls.map((c, i) => (
          <FrameView key={i} f={c} depth={depth + 1} />
        ))}
      </div>
    </details>
  );
}
