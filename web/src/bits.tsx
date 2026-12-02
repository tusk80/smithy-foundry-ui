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
  | "refresh"
  | "folder";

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
  folder: <path d="M2.5 4.5a1 1 0 0 1 1-1h3l1.5 1.5h4.5a1 1 0 0 1 1 1v6a1 1 0 0 1-1 1h-9a1 1 0 0 1-1-1z" />,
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

/** ChainK9's mark, which made Smithy. */
export function K9Mark() {
  return (
    <svg viewBox="205 125 650 770" aria-hidden="true" className="k9-mark">
      <path
        fill="currentColor"
        d="M 598.62 865.00 C587.55,843.26 522.43,719.90 503.88,685.50 L 493.09 665.51 L 481.80 657.46 C475.58,653.03 458.90,641.14 444.72,631.04 C430.54,620.93 419.29,612.35 419.72,611.97 C420.15,611.58 446.83,599.48 479.00,585.06 C511.17,570.65 541.28,557.07 545.89,554.90 C550.51,552.73 554.43,551.10 554.61,551.28 C554.80,551.46 551.69,554.34 547.72,557.69 C531.41,571.41 489.48,608.16 489.19,608.98 C488.85,609.95 502.90,621.28 529.50,641.50 C548.27,655.76 560.51,665.15 575.30,676.63 C580.69,680.82 585.22,684.07 585.38,683.87 C587.13,681.58 603.99,622.69 604.00,618.84 C604.00,617.71 610.18,613.81 623.25,606.71 L 642.50 596.24 L 662.00 595.07 C727.49,591.15 768.92,587.53 770.50,585.60 C771.05,584.92 780.41,572.64 791.30,558.30 C810.50,533.02 811.36,532.06 819.65,526.55 C824.35,523.42 828.38,521.05 828.61,521.28 C829.26,521.93 812.27,552.01 796.28,578.50 C788.31,591.70 781.70,602.61 781.58,602.73 C781.29,603.06 765.94,604.58 738.50,607.02 C725.85,608.14 712.12,609.74 708.00,610.58 C697.02,612.80 652.31,622.79 646.57,624.30 L 641.64 625.59 L 636.82 638.55 C621.02,680.93 613.44,707.69 609.01,736.73 C606.34,754.17 605.91,763.95 605.14,825.00 L 604.48 876.50 L 598.62 865.00 ZM 493.42 849.80 C466.13,832.06 344.07,750.25 297.00,718.15 C237.05,677.27 221.40,666.16 221.80,664.76 C222.14,663.55 238.48,637.10 262.71,598.50 C298.85,540.96 307.17,527.72 321.51,505.00 C351.73,457.11 358.08,446.65 357.65,445.53 C357.41,444.89 350.37,433.39 342.02,419.97 C333.67,406.54 326.45,394.83 325.97,393.94 C325.46,393.00 325.72,384.42 326.58,373.41 C328.16,353.16 334.05,279.45 336.52,249.00 C338.35,226.55 342.83,165.40 343.68,151.25 C344.02,145.61 344.57,141.01 344.90,141.02 C345.91,141.04 366.40,170.34 379.29,190.21 C403.48,227.49 408.42,235.18 437.74,281.21 C454.11,306.90 469.26,330.67 471.41,334.03 L 475.31 340.15 L 467.99 350.83 C460.31,362.02 440.03,390.75 419.50,419.50 C412.82,428.85 400.21,446.62 391.48,459.00 C382.75,471.38 372.41,486.00 368.49,491.50 C364.58,497.00 356.71,508.25 351.00,516.50 C345.29,524.75 336.43,537.47 331.31,544.76 C326.19,552.05 322.00,558.28 322.00,558.60 C322.00,559.47 328.45,554.07 383.55,507.00 C418.42,477.21 440.33,459.00 440.77,459.44 C441.99,460.66 398.76,553.21 369.04,613.00 C362.34,626.47 352.82,645.96 347.87,656.29 L 338.88 675.08 L 352.19 689.74 C359.51,697.81 383.05,723.53 404.50,746.90 C459.82,807.19 465.84,813.82 479.44,829.50 C492.90,845.02 499.47,853.00 498.79,853.00 C498.54,853.00 496.13,851.56 493.42,849.80 ZM 386.08 408.25 C390.05,401.79 399.82,385.98 407.80,373.12 L 422.31 349.75 L 421.00 346.12 C420.28,344.13 412.06,326.30 402.73,306.50 C393.41,286.70 381.06,260.38 375.29,248.00 C369.52,235.62 364.39,225.07 363.90,224.55 C363.37,223.99 362.97,237.41 362.92,257.55 C362.88,276.22 362.49,314.00 362.07,341.50 L 361.30 391.50 L 369.90 405.74 C374.63,413.58 378.58,419.99 378.68,419.99 C378.78,420.00 382.11,414.71 386.08,408.25 ZM 789.19 517.04 C781.71,505.41 780.45,503.96 776.69,502.59 C768.59,499.64 701.41,478.29 674.12,469.99 L 663.75 466.84 L 668.09 462.41 L 672.44 457.98 L 669.97 455.59 C663.53,449.36 627.83,423.82 614.00,415.54 C592.74,402.82 537.07,370.36 516.88,358.92 L 500.27 349.50 L 488.88 331.09 C482.62,320.97 476.86,311.68 476.08,310.44 C474.43,307.85 474.70,306.49 487.50,252.50 C491.67,234.90 496.17,215.55 497.50,209.50 C498.83,203.45 502.15,188.60 504.88,176.50 C507.61,164.40 510.39,151.67 511.06,148.22 C511.73,144.77 512.39,142.07 512.54,142.22 C513.14,142.84 536.66,216.00 548.00,252.50 C554.67,273.95 565.82,308.67 572.79,329.65 L 585.46 367.81 L 611.48 378.51 C625.79,384.40 639.05,389.96 640.94,390.86 C643.53,392.10 650.15,400.15 667.74,423.50 L 691.10 454.50 L 731.06 467.22 C753.04,474.22 786.21,484.49 804.76,490.05 C823.32,495.61 838.86,500.50 839.31,500.93 C840.47,502.06 830.34,512.79 826.10,514.92 C824.12,515.91 819.42,517.74 815.66,518.97 C810.98,520.51 807.25,522.61 803.87,525.61 C801.16,528.03 798.61,529.99 798.22,529.98 C797.82,529.98 793.76,524.15 789.19,517.04 ZM 548.80 330.75 C541.00,303.34 522.02,238.60 519.12,229.50 L 517.20 223.50 L 516.58 227.00 C515.93,230.61 507.44,313.65 506.35,327.02 L 505.74 334.55 L 516.50 339.02 C522.42,341.49 533.16,346.05 540.38,349.17 C547.60,352.29 553.99,354.88 554.60,354.92 C555.22,354.97 552.72,344.52 548.80,330.75 ZM 564.74 464.77 C562.51,461.44 540.67,435.54 532.14,426.13 C528.10,421.66 525.40,418.01 526.14,418.01 C528.13,418.03 587.94,438.15 598.63,442.39 C603.66,444.39 613.31,448.68 620.09,451.93 C631.93,457.59 632.28,457.85 628.96,458.39 C627.06,458.70 617.40,460.30 607.50,461.94 C597.60,463.57 586.35,465.18 582.50,465.49 C578.65,465.81 573.42,466.29 570.88,466.55 C566.89,466.97 566.04,466.72 564.74,464.77 Z"
      />
    </svg>
  );
}

/** ChainK9's report page for a token, on the chains ChainK9 checks; undefined on any other. */
export function chainK9Report(chainId: number, token: string) {
  const key: Record<number, string> = { 56: "bsc", 1: "eth", 8453: "base" };
  return key[chainId] ? `https://chaink9.com/token/${key[chainId]}/${token.toLowerCase()}` : undefined;
}

/** A ChainK9 banner: the mark, a headline, a line on what ChainK9 does, and a button to open it. */
export function K9Card(props: { href: string; title: ReactNode; children: ReactNode; cta: string }) {
  return (
    <a className="k9card" href={props.href} target="_blank" rel="noreferrer">
      <span className="k9card__mark">
        <K9Mark />
      </span>
      <span className="k9card__body">
        <span className="k9card__title">{props.title}</span>
        <span className="k9card__text">{props.children}</span>
      </span>
      <span className="k9card__cta">
        {props.cta}
        <Glyph name="out" />
      </span>
    </a>
  );
}
