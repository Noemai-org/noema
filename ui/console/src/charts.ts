// UI-08 CONSOLE-5 (REQ-UI-003; WCAG 2.2 AA; design note 18, A1901): the console's charts, drawn here as small SVG components with no library. Every chart has a title, a unit, the period and a table view; the table is the
// same numbers in the same order and is what a screen reader reads, and a person who wants it can switch to it. Colour never carries a meaning alone: a bar has its label and its number beside it, and a version
// change is a numbered mark with its words listed under the chart. The page draws what the backend sent and computes nothing but the width of a bar.
import { createElement as h, useId, useState, type ReactNode } from "react";
import type { Breakdown, Marker, Trend } from "./measure.js";
import { clockTime } from "./session.js";

/** A whole number with commas, never an unbroken run of digits (AGENT-13): the page's one way to write a count the backend sent as an integer. */
export function fmt(n: number): string {
  return n.toLocaleString("en-US", { maximumFractionDigits: 0 });
}

const W = 640;
const ROW = 30;
const LABEL_W = 250;

type Table = { caption: string; head: string[]; rows: string[][] };

/** A wide table scrolls sideways inside its own box, and a box that scrolls can be reached by keyboard and has a name (WCAG 2.2). The copy a screen reader reads under a chart is not a box a person scrolls. */
export function Scroll({ label, children, reachable = true }: { label: string; children?: ReactNode; reachable?: boolean }) {
  return h("div", reachable ? { className: "console-table-wrap", role: "region", "aria-label": label, tabIndex: 0 } : { className: "console-table-wrap" }, children);
}

function TableView({ table, reachable }: { table: Table; reachable: boolean }) {
  return h(Scroll, { label: table.caption, reachable }, h("table", { className: "console-table" },
    h("caption", null, table.caption),
    h("thead", null, h("tr", null, table.head.map((c) => h("th", { key: c, scope: "col" }, c)))),
    h("tbody", null, table.rows.map((r, i) => h("tr", { key: i }, r.map((c, j) => (j === 0 ? h("th", { key: j, scope: "row" }, c) : h("td", { key: j }, c))))))));
}

/** The frame every chart shares: title, unit and period in a caption, the drawing, and a button between the chart and its table. */
function Frame({ title, unit, period, draw, table, note }: { title: string; unit: string; period: string; draw: ReactNode; table: Table; note?: ReactNode }) {
  const [asTable, setAsTable] = useState(false);
  const id = useId();
  return h("figure", { className: "console-chart", "aria-labelledby": `${id}-cap` },
    h("figcaption", { id: `${id}-cap` }, h("strong", null, title), h("span", { className: "console-sub" }, ` · ${unit} · ${period}`)),
    h("button", { type: "button", "aria-pressed": asTable, onClick: () => setAsTable((v) => !v) }, asTable ? "Show as a chart" : "Show as a table"),
    asTable ? h(TableView, { table, reachable: true }) : h("div", null, h("div", { "aria-hidden": "true" }, draw), h("div", { className: "console-sr-only" }, h(TableView, { table, reachable: false }))),
    note ?? null);
}

/** Horizontal bars for a breakdown: the label, the bar, the count and its share on every row. */
export function BarChart({ b, period }: { b: Breakdown; period: string }) {
  const max = Math.max(1, ...b.rows.map((r) => r.count));
  const height = ROW * b.rows.length + 4;
  const draw = h("svg", { viewBox: `0 0 ${W} ${height}`, width: "100%", role: "presentation", className: "console-svg" },
    b.rows.map((r, i) => {
      const w = Math.max(2, Math.round(((W - LABEL_W - 120) * r.count) / max));
      const y = i * ROW + 2;
      return h("g", { key: r.label },
        h("text", { x: 0, y: y + 19, className: "console-svg-label" }, r.label.length > 34 ? `${r.label.slice(0, 33)}…` : r.label),
        h("rect", { x: LABEL_W, y: y + 4, width: w, height: ROW - 10, className: "console-bar" }),
        h("text", { x: LABEL_W + w + 8, y: y + 19, className: "console-svg-value" }, `${fmt(r.count)} (${r.share})`));
    }));
  return h(Frame, { title: b.name, unit: b.unit, period, draw, table: { caption: `${b.name}, ${b.unit}, ${period}`, head: ["Label", "Count", "Share"], rows: b.rows.map((r) => [r.label, fmt(r.count), r.share]) } });
}

const dayLabel = (iso: string): string => iso.slice(5, 10).replace("-", "/");

/** Columns for a trend: one for each UTC day, with the pack, policy and mode changes of the period marked and numbered, their words listed below. */
export function ColumnChart({ t, period }: { t: Trend; period: string }) {
  const n = t.points.length;
  const max = Math.max(1, ...t.points.map((p) => p.count));
  const slot = (W - 40) / n;
  const H = 150;
  const x = (iso: string): number => {
    const day = t.points.findIndex((p, i) => iso >= p.start && (i === n - 1 || iso < (t.points[i + 1] as { start: string }).start));
    return 40 + (day < 0 ? 0 : day) * slot + slot / 2;
  };
  const marks = t.markers.map((m, i) => ({ m, i: i + 1, at: x(m.at) }));
  const draw = h("svg", { viewBox: `0 0 ${W} ${H + 40}`, width: "100%", role: "presentation", className: "console-svg" },
    h("line", { x1: 36, y1: H, x2: W, y2: H, className: "console-axis" }),
    h("text", { x: 0, y: 12, className: "console-svg-value" }, fmt(max)),
    h("text", { x: 0, y: H, className: "console-svg-value" }, "0"),
    t.points.map((p, i) => {
      const hh = p.count === 0 ? 1 : Math.max(2, Math.round(((H - 24) * p.count) / max));
      return h("g", { key: p.start },
        h("rect", { x: 40 + i * slot + slot * 0.15, y: H - hh, width: slot * 0.7, height: hh, className: "console-bar" }),
        n <= 15 || i % Math.ceil(n / 10) === 0 ? h("text", { x: 40 + i * slot + slot / 2, y: H + 16, textAnchor: "middle", className: "console-svg-label" }, dayLabel(p.start)) : null);
    }),
    marks.map(({ i, at }) => h("g", { key: i },
      h("line", { x1: at, y1: 14, x2: at, y2: H, className: "console-marker-line" }),
      h("polygon", { points: `${at - 6},12 ${at + 6},12 ${at},22`, className: "console-marker-head" }),
      h("text", { x: at, y: H + 34, textAnchor: "middle", className: "console-svg-label" }, String(i)))));
  const note = t.markers.length === 0 ? h("p", { className: "console-sub" }, "No pack, policy or mode change in this period.")
    : h("ol", { className: "console-markers", "aria-label": "Changes marked on the chart" }, t.markers.map((m: Marker) => h("li", { key: `${m.at}${m.text}` }, `${m.text} (${m.at.slice(0, 10)}, ${clockTime(m.at)})`)));
  return h(Frame, {
    title: t.name, unit: t.unit, period, draw, note,
    table: { caption: `${t.name}, ${t.unit}, ${period}`, head: ["Day (UTC)", "Count"], rows: t.points.map((p) => [p.start.slice(0, 10), fmt(p.count)]) },
  });
}
