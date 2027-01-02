// UI-08 CONSOLE-5 (REQ-UI-003, A1903; WCAG 2.2 AA): how a figure is drawn. The backend's words are the figure: a number it read, `No data`, or `No source` with the reason; the page never turns a missing figure into a
// zero, never works out a rate, and gives every figure the link to its definition by the id the backend sent. A tile that opens a list links to that screen.
import { createElement as h, type ReactNode } from "react";
import type { Comparison, Measure, Opens, Rate, Spread } from "./measure.js";

export const definitionHref = (id: string): string => `/definitions#${id}`;

export function DefinitionLink({ id, name }: { id: string; name: string }) {
  return h("a", { className: "console-definition", href: definitionHref(id), "aria-label": `Definition of ${name}` }, "Definition");
}

function OpensLink({ opens, name }: { opens: Opens; name: string }) {
  if (!opens) return null;
  const href = `/${opens.screen}`;
  return h("a", { href, "aria-label": `Open the list behind ${name}` }, "Open the list");
}

function Missing({ status, text, why }: { status: string; text: string; why: string | null }) {
  return h("span", null, h("span", { className: `console-state console-state-${status === "NO_SOURCE" ? "nosource" : "nodata"}` }, text), why ? h("span", { className: "console-sub console-why" }, ` ${why}`) : null);
}

/** A count: its number as the backend wrote it, or `No data` or `No source` and why. */
export function Tile({ m, extra }: { m: Measure; extra?: ReactNode }) {
  return h("div", { className: "console-tile", role: "group", "aria-label": m.name },
    h("h3", null, m.name),
    h("p", { className: "console-figure" }, m.status === "VALUE" ? m.text : h(Missing, { status: m.status, text: m.text, why: null })),
    m.status === "NO_SOURCE" && m.why ? h("p", { className: "console-sub" }, m.why) : null,
    extra ?? null,
    h("p", { className: "console-links" }, h(OpensLink, { opens: m.opens, name: m.name }), h(DefinitionLink, { id: m.id, name: m.name })));
}

/** A figure for this period and the previous one, with how it moved in the backend's words. */
export function CompareTile({ c }: { c: Comparison }) {
  const cur = c.current;
  return h("div", { className: "console-tile", role: "group", "aria-label": c.name },
    h("h3", null, c.name),
    h("p", { className: "console-figure" }, cur.status === "VALUE" ? cur.text : h(Missing, { status: cur.status, text: cur.text, why: null })),
    h("p", { className: "console-sub" }, `Before: ${c.previous.status === "VALUE" ? c.previous.text : c.previous.text}. ${c.change}.`),
    h("p", { className: "console-links" }, h(OpensLink, { opens: cur.opens, name: c.name }), h(DefinitionLink, { id: cur.id, name: c.name })));
}

/** A rate: always its numerator and denominator in words, never a bare percentage. */
export function RateTile({ r }: { r: Rate }) {
  return h("div", { className: "console-tile", role: "group", "aria-label": r.name },
    h("h3", null, r.name),
    h("p", { className: "console-figure" }, r.status === "VALUE" ? r.text : h(Missing, { status: r.status, text: r.text, why: null })),
    r.status === "NO_SOURCE" && r.why ? h("p", { className: "console-sub" }, r.why) : null,
    h("p", { className: "console-links" }, h(DefinitionLink, { id: r.id, name: r.name })));
}

/** Median and 95th percentile of a duration, the pairs they come from and how many were still open and left out. */
export function SpeedRow({ s }: { s: Spread }) {
  return h("tr", null,
    h("th", { scope: "row" }, s.name),
    s.status === "VALUE"
      ? h("td", null, s.text)
      : h("td", null, h(Missing, { status: s.status, text: s.text, why: s.why })),
    h("td", null, s.sample === null ? "" : String(s.sample)),
    h("td", null, s.stillOpen === null ? "" : String(s.stillOpen)),
    h("td", null, s.clockNote ?? "", " ", h(DefinitionLink, { id: s.id, name: s.name })));
}
