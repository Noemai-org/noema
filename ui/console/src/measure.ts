// UI-08 CONSOLE-5 (REQ-UI-003, AGENT-13, AGENT-15; A1903): the page's view of the figure shapes of console-measure.v1. The page shows only what the backend verified, in the backend's words, and counts nothing: each
// parser checks that a value is exactly its shape before anything is drawn. A figure is a VALUE, `No data` or `No source`, and a figure that is not a VALUE carries no number, not even zero; a rate carries its
// numerator and its denominator; money is integer minor units, one row for each currency.
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (see session.ts). The contracts' own fixtures hold these parsers to the contracts (test/console-figures.test.mjs).
import { hasDigitRun } from "./digitrun.js";
import { closed, isObject, label, stamp, SCREEN_ORDER, type Screen } from "./session.js";

const MAX_SAFE = 9007199254740991;
const METRIC_ID = /^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)+$/u;
const CURRENCY = /^[A-Z]{3}$/u;

export type Status = "VALUE" | "NO_DATA" | "NO_SOURCE";
export type Opens = { screen: Screen; filter: string | null } | null;

export function whole(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= MAX_SAFE;
}
export function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v);
}
export function metricId(v: unknown): v is string {
  return typeof v === "string" && v.length <= 64 && METRIC_ID.test(v);
}
function status(v: unknown): Status | undefined {
  return v === "VALUE" || v === "NO_DATA" || v === "NO_SOURCE" ? v : undefined;
}
function nullableWhole(v: unknown): number | null | undefined {
  return v === null ? null : whole(v) ? v : undefined;
}
function nullablePlain(v: unknown): string | null | undefined {
  return v === null ? null : plain(v) ? v : undefined;
}
// the words a figure with no number says: `No data`, or `No source` (and `No comparison source` where the enterprise would supply the comparison)
function words(st: Status, text: string): boolean {
  if (st === "VALUE") return true;
  if (st === "NO_DATA") return text === "No data";
  return text === "No source" || text === "No comparison source";
}
// the reason a figure has no source, and none for one that has
function reasonOk(st: Status, why: string | null): boolean {
  return st === "NO_SOURCE" ? why !== null : why === null;
}

function opensOf(v: unknown): Opens | undefined {
  if (v === null) return null;
  if (!closed(v, ["screen", "filter"])) return undefined;
  const screen = SCREEN_ORDER.find((s) => s === v["screen"]);
  const f = v["filter"];
  if (!screen || !(f === null || label(f, 80))) return undefined;
  return { screen, filter: f };
}

export type Measure = { id: string; name: string; status: Status; value: number | null; text: string; why: string | null; opens: Opens };

export function parseMeasure(v: unknown): Measure | undefined {
  if (!closed(v, ["metric_id", "name", "status", "value", "text", "why", "opens"])) return undefined;
  const st = status(v["status"]);
  const value = nullableWhole(v["value"]);
  const why = nullablePlain(v["why"]);
  const opens = opensOf(v["opens"]);
  if (!metricId(v["metric_id"]) || !label(v["name"], 80) || !st || value === undefined || !label(v["text"], 80) || why === undefined || opens === undefined) return undefined;
  if ((st === "VALUE") !== (value !== null) || !words(st, v["text"]) || !reasonOk(st, why)) return undefined;
  return { id: v["metric_id"], name: v["name"], status: st, value, text: v["text"], why, opens };
}

export type Rate = { id: string; name: string; status: Status; numerator: number | null; denominator: number | null; text: string; why: string | null; opens: Opens };

export function parseRate(v: unknown): Rate | undefined {
  if (!closed(v, ["metric_id", "name", "status", "numerator", "denominator", "text", "why", "opens"])) return undefined;
  const st = status(v["status"]);
  const n = nullableWhole(v["numerator"]);
  const d = nullableWhole(v["denominator"]);
  const why = nullablePlain(v["why"]);
  const opens = opensOf(v["opens"]);
  if (!metricId(v["metric_id"]) || !label(v["name"], 80) || !st || n === undefined || d === undefined || !label(v["text"], 80) || why === undefined || opens === undefined) return undefined;
  if (!words(st, v["text"]) || !reasonOk(st, why)) return undefined;
  if (st === "VALUE" ? n === null || d === null || d < 1 : n !== null || d !== null) return undefined;
  return { id: v["metric_id"], name: v["name"], status: st, numerator: n, denominator: d, text: v["text"], why, opens };
}

export type Spread = { id: string; name: string; status: Status; medianSeconds: number | null; p95Seconds: number | null; sample: number | null; stillOpen: number | null; text: string; why: string | null; clockNote: string | null };

export function parseSpread(v: unknown): Spread | undefined {
  if (!closed(v, ["metric_id", "name", "status", "median_seconds", "p95_seconds", "sample", "still_open", "text", "why", "clock_note"])) return undefined;
  const st = status(v["status"]);
  const med = nullableWhole(v["median_seconds"]);
  const p95 = nullableWhole(v["p95_seconds"]);
  const sample = nullableWhole(v["sample"]);
  const open = nullableWhole(v["still_open"]);
  const why = nullablePlain(v["why"]);
  const note = nullablePlain(v["clock_note"]);
  if (!metricId(v["metric_id"]) || !label(v["name"], 80) || !st || med === undefined || p95 === undefined || sample === undefined || open === undefined || !label(v["text"], 80) || why === undefined || note === undefined) return undefined;
  if (!words(st, v["text"]) || !reasonOk(st, why)) return undefined;
  if (st === "VALUE" ? med === null || p95 === null || sample === null || sample < 1 || open === null : med !== null || p95 !== null || sample !== null || open !== null) return undefined;
  return { id: v["metric_id"], name: v["name"], status: st, medianSeconds: med, p95Seconds: p95, sample, stillOpen: open, text: v["text"], why, clockNote: note };
}

export type Comparison = { name: string; current: Measure; previous: Measure; change: string };

export function parseComparison(v: unknown): Comparison | undefined {
  if (!closed(v, ["name", "current", "previous", "change"])) return undefined;
  const cur = parseMeasure(v["current"]);
  const prev = parseMeasure(v["previous"]);
  if (!label(v["name"], 80) || !cur || !prev || !label(v["change"], 80)) return undefined;
  return { name: v["name"], current: cur, previous: prev, change: v["change"] };
}

export type BreakdownRow = { label: string; count: number; share: string };
export type Breakdown = { id: string; name: string; status: Status; unit: string; total: number | null; rows: BreakdownRow[]; text: string; why: string | null };

export function parseBreakdown(v: unknown): Breakdown | undefined {
  if (!closed(v, ["metric_id", "name", "status", "unit", "total", "rows", "text", "why"])) return undefined;
  const st = status(v["status"]);
  const total = nullableWhole(v["total"]);
  const why = nullablePlain(v["why"]);
  const raw = v["rows"];
  if (!metricId(v["metric_id"]) || !label(v["name"], 80) || !st || !label(v["unit"], 80) || total === undefined || !Array.isArray(raw) || raw.length > 60 || !label(v["text"], 80) || why === undefined) return undefined;
  if (!words(st, v["text"]) || !reasonOk(st, why)) return undefined;
  const rows: BreakdownRow[] = [];
  let sum = 0;
  for (const r of raw) {
    if (!closed(r, ["label", "count", "share"]) || !label(r["label"], 80) || !whole(r["count"]) || !label(r["share"], 80)) return undefined;
    rows.push({ label: r["label"], count: r["count"], share: r["share"] });
    sum += r["count"];
  }
  if (st === "VALUE" ? total === null || total < 1 || rows.length < 1 || sum !== total : total !== null || rows.length !== 0) return undefined;
  return { id: v["metric_id"], name: v["name"], status: st, unit: v["unit"], total, rows, text: v["text"], why };
}

export type Marker = { at: string; kind: "PACK" | "POLICY" | "MODE"; text: string };
export type TrendPoint = { start: string; count: number };
export type Trend = { id: string; name: string; status: Status; unit: string; points: TrendPoint[]; markers: Marker[]; text: string; why: string | null };

export function parseMarker(v: unknown): Marker | undefined {
  if (!closed(v, ["at", "kind", "text"])) return undefined;
  const kind = v["kind"] === "PACK" || v["kind"] === "POLICY" || v["kind"] === "MODE" ? v["kind"] : undefined;
  if (!stamp(v["at"]) || !kind || !label(v["text"], 80)) return undefined;
  return { at: v["at"], kind, text: v["text"] };
}

export function parseTrend(v: unknown): Trend | undefined {
  if (!closed(v, ["metric_id", "name", "status", "unit", "points", "markers", "text", "why"])) return undefined;
  const st = status(v["status"]);
  const why = nullablePlain(v["why"]);
  const rawP = v["points"];
  const rawM = v["markers"];
  if (!metricId(v["metric_id"]) || !label(v["name"], 80) || !st || !label(v["unit"], 80) || !Array.isArray(rawP) || rawP.length > 62 || !Array.isArray(rawM) || rawM.length > 60 || !label(v["text"], 80) || why === undefined) return undefined;
  if (!words(st, v["text"]) || !reasonOk(st, why)) return undefined;
  const points: TrendPoint[] = [];
  for (const p of rawP) {
    if (!closed(p, ["start", "count"]) || !stamp(p["start"]) || !whole(p["count"])) return undefined;
    if (points.length > 0 && (points[points.length - 1] as TrendPoint).start >= p["start"]) return undefined; // one point for each day, in time order
    points.push({ start: p["start"], count: p["count"] });
  }
  const markers: Marker[] = [];
  for (const m of rawM) {
    const mk = parseMarker(m);
    if (!mk) return undefined;
    markers.push(mk);
  }
  if (st === "VALUE" ? points.length < 1 : points.length !== 0) return undefined;
  return { id: v["metric_id"], name: v["name"], status: st, unit: v["unit"], points, markers, text: v["text"], why };
}

export type Money = { amountMinor: number; currency: string };
export type MoneyRow = { currency: string; verifiedCorrectedMinor: number; currentExposureMinor: number; limit: Money | null; text: string };

export function parseMoneyRow(v: unknown): MoneyRow | undefined {
  if (!closed(v, ["currency", "verified_corrected_minor", "current_exposure_minor", "limit", "text"])) return undefined;
  const limit = v["limit"];
  let lim: Money | null = null;
  if (limit !== null) {
    if (!closed(limit, ["amount_minor", "currency"]) || !whole(limit["amount_minor"]) || typeof limit["currency"] !== "string" || !CURRENCY.test(limit["currency"])) return undefined;
    lim = { amountMinor: limit["amount_minor"], currency: limit["currency"] };
  }
  if (typeof v["currency"] !== "string" || !CURRENCY.test(v["currency"]) || !whole(v["verified_corrected_minor"]) || !whole(v["current_exposure_minor"]) || !label(v["text"], 80)) return undefined;
  return { currency: v["currency"], verifiedCorrectedMinor: v["verified_corrected_minor"], currentExposureMinor: v["current_exposure_minor"], limit: lim, text: v["text"] };
}

export { isObject };
