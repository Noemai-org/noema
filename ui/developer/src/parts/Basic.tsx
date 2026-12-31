import type { ReactNode } from "react";

export type Tone = "neutral" | "happened" | "unknown" | "refused" | "information" | "did-not-happen";

export function Chip({ tone = "neutral", children }: { tone?: Tone; children: ReactNode }) {
  return <span className="chip" data-part="chip" data-tone={tone}>{children}</span>;
}
export function Panel({ tone = "neutral", children, label }: { tone?: Tone; children: ReactNode; label?: string }) {
  return <section className="panel" data-part="panel" data-tone={tone} aria-label={label}>{children}</section>;
}
/** A control that is a real link to a real place (a screen or an anchor). A control never reads as available when it is not (disabled keeps its reason on the page). */
export function LinkButton({ href, primary, stop, children }: { href: string; primary?: boolean; stop?: boolean; children: ReactNode }) {
  return <a className="btn" data-part="button" data-primary={primary ? "true" : undefined} data-stop={stop ? "true" : undefined} href={href}>{children}</a>;
}
export function Button({ id, primary, stop, disabledReason, children }: { id: string; primary?: boolean; stop?: boolean; disabledReason?: string; children: ReactNode }) {
  return (
    <button type="button" className="btn" data-part="button" data-action={id} data-primary={primary ? "true" : undefined} data-stop={stop ? "true" : undefined}
      aria-disabled={disabledReason ? "true" : undefined} aria-describedby={disabledReason ? `${id}-why` : undefined}>{children}</button>
  );
}
/** A literal: text that is data, not words (code, identifiers, contract names). Data is marked so the re-skin test can tell it from copy. */
export function Lit({ children }: { children: ReactNode }) {
  return <code data-literal="">{children}</code>;
}
export function CodeBlock({ label, language, code }: { label: string; language: string; code: string }) {
  return (
    <figure data-part="code" className="figure">
      <figcaption className="faded">{label}</figcaption>
      <pre data-literal="" data-language={language}><code>{code}</code></pre>
    </figure>
  );
}
export function Table({ caption, captionLiteral, head, rows, literalCols = [] }: { caption: string; captionLiteral?: boolean; head: readonly string[]; rows: readonly (readonly ReactNode[])[]; literalCols?: readonly number[] }) {
  return (
    <table data-part="table">
      <caption className="faded">{captionLiteral ? <code data-literal="">{caption}</code> : caption}</caption>
      <thead><tr>{head.map((h, i) => <th key={i} scope="col">{h}</th>)}</tr></thead>
      <tbody>{rows.map((r, ri) => <tr key={ri}>{r.map((c, ci) => literalCols.includes(ci) ? <td key={ci}><code data-literal="">{c}</code></td> : <td key={ci}>{c}</td>)}</tr>)}</tbody>
    </table>
  );
}
