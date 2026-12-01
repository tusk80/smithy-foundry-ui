import clsx from "clsx";
import { useState, type ReactNode } from "react";

export function short(addr: string) {
  if (addr.length === 42) return `${addr.slice(0, 6)}…${addr.slice(-4)}`;
  if (addr.length === 66) return `${addr.slice(0, 10)}…${addr.slice(-6)}`;
  return addr;
}

/** A decimal string with thousands separators: "1234567.5" -> "1,234,567.5". */
export function amount(v?: string) {
  if (!v || !/^\d+(\.\d+)?$/.test(v)) return v ?? "";
  const [whole, frac] = v.split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
  return frac ? `${grouped}.${frac}` : grouped;
}

export const ZERO = "0x0000000000000000000000000000000000000000";

/**
 * An address in mono. A click copies all of it; the arrow opens it in the chain's explorer.
 * In full, the first six and last four characters are in ink and the middle is quieter.
 */
export function Address(props: { value: string; explorer?: string; label?: string; full?: boolean; hot?: boolean }) {
  const { value, explorer, label, full, hot } = props;
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard?.writeText(value).then(
      () => {
        setCopied(true);
        setTimeout(() => setCopied(false), 1400);
      },
      () => {},
    );
  };
  return (
    <span className={clsx("addr", hot && "addr--hot")}>
      {label && <span className="addr__label">{label}</span>}
      <button type="button" className="addr__btn mono" onClick={copy} title={`Copy ${value}`}>
        {full && value.length === 42 ? (
          <span className="addr__full">
            <span className="addr__edge">{value.slice(0, 6)}</span>
            <span className="addr__mid">{value.slice(6, -4)}</span>
            <span className="addr__edge">{value.slice(-4)}</span>
          </span>
        ) : (
          <span className="addr__edge">{short(value)}</span>
        )}
        <span className="addr__copy" aria-live="polite">
          {copied ? "copied" : <Glyph name="copy" />}
        </span>
      </button>
      {explorer && (
        <a
          className="addr__out"
          href={`${explorer}/address/${value}`}
          target="_blank"
          rel="noreferrer"
          title="Open in the explorer"
          aria-label="Open in the explorer"
        >
          <Glyph name="out" />
        </a>
      )}
    </span>
  );
}

export type Tone = "ok" | "warn" | "hot" | "muted" | "wait";

/** What happened to a step or a call: an icon, then a word. */
export function Status({ tone, children }: { tone: Tone; children: ReactNode }) {
  const icon = tone === "ok" ? "check" : tone === "hot" ? "no" : tone === "warn" ? "warn" : undefined;
  return (
    <span className={clsx("status", `status--${tone}`)}>
      {icon && <Glyph name={icon} />}
      {children}
    </span>
  );
}

/** How a tax reads: fine under 5%, a warning under 20%, hot above. */
export function taxTone(pct: number): Tone {
  return pct < 5 ? "ok" : pct < 20 ? "warn" : "hot";
}

export function Spinner() {
  return <span className="spinner" aria-hidden="true" />;
}

/** Smithy's mark: an anvil with one spark. */
export function Logo() {
  return (
    <svg width="20" height="20" viewBox="0 0 24 24" aria-hidden="true" className="logo">
      <path
        d="M2 7.2c2.4 0 3.9-.5 4.6-1.7h13.9v3.1c-2.2.1-3.9.9-4.4 2.9l1 3.1h1.7v2.9H5.8v-2.9h1.8l1-3.1C8 9.3 5.6 8.4 2 8.4z"
        fill="currentColor"
      />
      <circle cx="21.2" cy="2.8" r="1.5" fill="var(--heat)" />
    </svg>
  );
}

type GlyphName =
  | "undo"
  | "reset"
  | "close"
  | "chev"
  | "enter"
  | "check"
  | "no"
  | "warn"
  | "copy"
  | "out"
  | "file"
  | "load"
  | "refresh";

const glyphs: Record<GlyphName, ReactNode> = {
  undo: (
    <>
      <path d="M5.5 3.5 2.5 6.5l3 3" />
      <path d="M2.5 6.5h7a4 4 0 0 1 0 8H7" />
    </>
  ),
  reset: (
    <>
      <path d="M2.8 8a5.2 5.2 0 1 0 1.6-3.8" />
      <path d="M2.5 2v3h3" />
    </>
  ),
  close: <path d="m4 4 8 8M12 4l-8 8" />,
  chev: <path d="m4 6 4 4 4-4" />,
  enter: (
    <>
      <path d="M12.5 3.5v5h-9" />
      <path d="m6 6-2.5 2.5L6 11" />
    </>
  ),
  check: <path d="m3.5 8.5 3 3 6-7" />,
  no: (
    <>
      <circle cx="8" cy="8" r="5.75" />
      <path d="m3.95 3.95 8.1 8.1" />
    </>
  ),
  warn: (
    <>
      <path d="M8 2.2 14.3 13H1.7L8 2.2Z" />
      <path d="M8 6.5v3M8 11.3v.01" />
    </>
  ),
  copy: (
    <>
      <rect x="5.5" y="5.5" width="8" height="8" rx="1.8" />
      <path d="M10.5 2.5h-6a2 2 0 0 0-2 2v6" />
    </>
  ),
  out: (
    <>
      <path d="M6.5 3.5h-3v9h9v-3" />
      <path d="M9 2.5h4.5V7M13.5 2.5 7.5 8.5" />
    </>
  ),
  file: (
    <>
      <path d="M8 2.5v7.5M4.8 7 8 10.2 11.2 7" />
      <path d="M2.5 11v2.5h11V11" />
    </>
  ),
  load: (
    <>
      <path d="M8 10.5V3M4.8 6.2 8 3l3.2 3.2" />
      <path d="M2.5 11v2.5h11V11" />
    </>
  ),
  refresh: (
    <>
      <path d="M13.2 8a5.2 5.2 0 1 1-1.6-3.8" />
      <path d="M13.5 2v3h-3" />
    </>
  ),
};

/** Line icons at 16px with a 1.6 stroke. */
export function Glyph({ name, className }: { name: GlyphName; className?: string }) {
  return (
    <svg viewBox="0 0 16 16" aria-hidden="true" className={clsx("icon", className)}>
      {glyphs[name]}
    </svg>
  );
}

/**
 * An amount that pops in when its step lands: each digit rises from below, sharpens out of a
 * blur, overshoots a touch and settles; the last two digits land a beat behind. Amounts that were
 * already there when the page opened are shown still.
 */
export function Pop({ value, fresh }: { value: string; fresh: boolean }) {
  if (!fresh) return <span className="mono">{value}</span>;
  const chars = [...value];
  const digits = chars.flatMap((c, i) => (/\d/.test(c) ? [i] : []));
  const last = digits[digits.length - 1];
  const prev = digits[digits.length - 2];
  return (
    <span className="mono pop" aria-label={value} role="text">
      {chars.map((c, i) =>
        /\d/.test(c) ? (
          <span key={i} aria-hidden="true" className="pop__d" data-beat={i === last ? 2 : i === prev ? 1 : undefined}>
            {c}
          </span>
        ) : (
          <span key={i} aria-hidden="true">
            {c}
          </span>
        ),
      )}
    </span>
  );
}

/** A grey "show more" chevron button's look, for a whole row that opens. */
export function Chevron() {
  return (
    <span className="tog" aria-hidden="true">
      <Glyph name="chev" />
    </span>
  );
}
