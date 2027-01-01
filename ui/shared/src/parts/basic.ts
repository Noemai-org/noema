import { createElement as h, type ReactNode } from "react";
import { shell, type Stateful } from "./types.js";

/** The Brand part (11B): the Decurrent logo and the name, linking to the surface's home, with the surface's own name beside it. The frame draws it; a screen cannot omit it or add a second one. */
export function Brand(p: { home: string; logoSrc: string; logoReversedSrc: string; name: string; surface: string }): ReactNode {
  // both variants are in the markup and the token --brand-normal-display / --brand-reversed-display picks one: a screen never chooses (11B)
  return h("a", { className: "ds-brand", href: p.home }, h("img", { className: "ds-logo ds-logo-normal", src: p.logoSrc, alt: p.name }), h("img", { className: "ds-logo ds-logo-reversed", src: p.logoReversedSrc, alt: "", "aria-hidden": "true" }),
    h("span", { className: "ds-brand-name" }, p.name), h("span", { className: "ds-surface" }, p.surface));
}

export function Button(p: { label: string; kind?: "primary" | "secondary" | "stop"; href?: string; name?: string; value?: string; equal?: boolean; disabled?: boolean }): ReactNode {
  const className = `ds-button ds-button-${p.kind ?? "secondary"}${p.equal ? " ds-button-equal" : ""}`;
  return p.href !== undefined ? h("a", { className, href: p.href }, p.label)
    : h("button", { className, type: "submit", name: p.name, value: p.value, disabled: p.disabled }, p.label);
}

export function Panel(p: Stateful & { title: string; children?: ReactNode }): ReactNode {
  return shell("ds-panel", p, () => [h("h2", { key: "t", className: "ds-section-title" }, p.title), p.children]);
}

export interface TableData { caption: string; columns: string[]; rows: string[][] }
export function Table(p: Stateful & TableData): ReactNode {
  return shell("ds-table-part", p, () => h("table", { className: "ds-table" }, h("caption", null, p.caption),
    h("thead", null, h("tr", null, ...p.columns.map((c) => h("th", { key: c, scope: "col" }, c)))),
    h("tbody", null, ...p.rows.map((r, i) => h("tr", { key: i }, ...r.map((cell, j) => h("td", { key: j }, cell)))))));
}

export interface Stage { name: string; reached: boolean; time?: string; what?: string }
/** The stage list: the stages as the contract names them (the caller passes the nine; this part draws what it is given and marks what was not reached). */
export function StageList(p: Stateful & { label: string; stages: Stage[]; notReached: string }): ReactNode {
  return shell("ds-stages", p, () => h("ol", { className: "ds-stage-list", "aria-label": p.label }, ...p.stages.map((s) => h("li", { key: s.name, className: s.reached ? "ds-stage" : "ds-stage ds-stage-rest" },
    h("strong", null, s.name), s.time ? h("span", { className: "ds-mono" }, s.time) : null, h("span", null, s.reached ? (s.what ?? "") : p.notReached)))));
}

export function StopPanel(p: Stateful & { title: string; scope: string; armed: boolean; arm: string; confirm: string; cancel: string; action: string; cancelHref: string }): ReactNode {
  return shell("ds-stop", p, () => [h("h2", { key: "t", className: "ds-section-title" }, p.title), h("p", { key: "s" }, p.scope),
    p.armed ? h("form", { key: "f", method: "post", action: p.action }, h(Button, { label: p.confirm, kind: "stop", name: "stop", value: "confirm" }), h(Button, { label: p.cancel, href: p.cancelHref }))
      : h(Button, { key: "a", label: p.arm, kind: "stop", href: `${p.action}?arm=1` })]);
}

export type BrakeStatus = "on" | "off" | "finishing" | "settled";
/** The brake bar: its state is said in words and an icon, never by colour alone. `{n}` in the finishing and settled words is the count. */
export function BrakeBar(p: { status: BrakeStatus; count: number; label: string; words: Record<BrakeStatus, string>; stopLabel: string; stopHref: string }): ReactNode {
  const say = p.words[p.status].replace("{n}", p.count > 9999 ? "9999+" : String(p.count));
  return h("div", { className: `ds-brake ds-brake-${p.status}`, role: "status", "aria-label": p.label }, h("span", { className: `ds-icon ds-icon-brake-${p.status}`, "aria-hidden": "true" }), h("span", { className: "ds-brake-words" }, say),
    h("a", { className: "ds-button ds-button-stop", href: p.stopHref }, p.stopLabel));
}
