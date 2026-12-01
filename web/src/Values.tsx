import type { Value } from "./types";

/** A decoded value: scalars inline, arrays and tuples as nested lists. */
export function ValueView({ v }: { v: Value }) {
  return (
    <div className="val">
      {v.name && <span className="val-name">{v.name}</span>}
      <span className="val-type mono">{v.type}</span>
      {Array.isArray(v.value) ? (
        v.value.length === 0 ? (
          <span className="val-v dim">[]</span>
        ) : (
          <div className="val-list">
            {v.value.map((x, i) => (
              <ValueView key={i} v={x.name ? x : { ...x, name: `[${i}]` }} />
            ))}
          </div>
        )
      ) : (
        <code className="val-v mono">{String(v.value)}</code>
      )}
    </div>
  );
}

export function ValueList({ values }: { values?: Value[] }) {
  if (!values || values.length === 0) return <span className="dim">no return value</span>;
  return (
    <div className="vals">
      {values.map((v, i) => (
        <ValueView key={i} v={v} />
      ))}
    </div>
  );
}

/** One line form of a value list, for call trees: transfer(to=0x…, amount=5). */
export function inline(values?: Value[]): string {
  if (!values) return "";
  return values
    .map((v) => {
      const body = Array.isArray(v.value) ? `(${inline(v.value)})` : String(v.value);
      return v.name ? `${v.name}=${body}` : body;
    })
    .join(", ");
}
