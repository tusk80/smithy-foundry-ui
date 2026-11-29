import { useState } from "react";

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

/** An address shown short, with a copy button and an explorer link. */
export function Address({ value, explorer, label }: { value: string; explorer?: string; label?: string }) {
  const [copied, setCopied] = useState(false);
  const copy = () => {
    navigator.clipboard?.writeText(value).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1200);
    });
  };
  return (
    <span className="addr">
      {label && <span className="addr-label">{label}</span>}
      <code title={value}>{short(value)}</code>
      <button type="button" className="icon-btn" onClick={copy} aria-label="Copy address" title="Copy">
        {copied ? "✓" : "⧉"}
      </button>
      {explorer && (
        <a
          className="icon-btn"
          href={`${explorer}/address/${value}`}
          target="_blank"
          rel="noreferrer"
          title="Open in explorer"
          aria-label="Open in explorer"
        >
          ↗
        </a>
      )}
    </span>
  );
}

/** Tax as a coloured badge: green under 5%, amber under 20%, red above. */
export function TaxBadge({ pct, label }: { pct?: number; label?: string }) {
  if (pct === undefined || pct === null) return null;
  const level = pct < 5 ? "good" : pct < 20 ? "warn" : "bad";
  return (
    <span className={`badge tax ${level}`}>
      {label ? `${label} ` : ""}
      {pct.toFixed(2)}%
    </span>
  );
}

export function Spinner() {
  return <span className="spinner" aria-hidden="true" />;
}

export function Logo() {
  return (
    <svg className="logo" viewBox="0 0 32 32" aria-hidden="true">
      <path d="M3 10 L8 12 H27 V16 H22 L20 20 H24 L25 24 H9 L10 20 H14 L12 16 H10 Q5 15 3 10 Z" fill="currentColor" />
      <circle cx="19" cy="7" r="2.2" fill="var(--hot)" />
    </svg>
  );
}
