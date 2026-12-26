import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { parseMeasure, parseRate, parseSpread, parseComparison, parseBreakdown, parseTrend, parseMoneyRow, parseMarker } from "../build/console/measure.js";
import { parseDashboard, dashboardPath } from "../build/console/dashboard.js";
import { parseAnalytics, analyticsPath, exportPath, EMPTY_FILTERS } from "../build/console/analytics.js";
import { parseDefinitions } from "../build/console/definitions.js";

// UI-08 CONSOLE-5 (REQ-UI-003, AGENT-13, AGENT-15; A1903): the page's view of console-dashboard.v1, console-analytics.v1, console-definitions.v1 and the figure shapes of console-measure.v1. The page shows only what the
// backend verified, in its words: a figure is a VALUE, `No data` or `No source` and never a zero it did not read; a rate always has its numerator and denominator; money is per currency. The hand-written parsers are
// held to the contracts by the contracts' own fixtures: every valid fixture parses and every invalid one is no answer at all. SYNTHETIC values.

const fixtures = (kind, name) => {
  const dir = new URL(`../../contracts/fixtures/${kind}/${name}/`, import.meta.url);
  return readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir), "utf8"))]);
};
const valid = (name, file) => JSON.parse(readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${file}.json`, import.meta.url), "utf8"));

for (const [name, parse] of [["console-dashboard", parseDashboard], ["console-analytics", parseAnalytics], ["console-definitions", parseDefinitions]]) {
  test(`every valid ${name} fixture is read, and every invalid one is no answer`, () => {
    const ok = fixtures("valid", name);
    assert.ok(ok.length >= 1);
    for (const [f, doc] of ok) assert.notEqual(parse(doc), undefined, `${name}/${f} must parse`);
    const bad = fixtures("invalid", name);
    assert.ok(bad.length >= 2);
    for (const [f, doc] of bad) assert.equal(parse(doc), undefined, `${name}/${f} must not parse`);
  });
}

const shapes = { Measure: parseMeasure, Rate: parseRate, Spread: parseSpread, Comparison: parseComparison, Breakdown: parseBreakdown, Trend: parseTrend, MoneyRow: parseMoneyRow, Marker: parseMarker };
test("every valid figure shape of console-measure is read, and every invalid one is no answer", () => {
  for (const [f, doc] of fixtures("valid", "console-measure")) {
    const parse = shapes[f.split("__")[0]];
    if (parse) assert.notEqual(parse(doc), undefined, `console-measure/${f} must parse`);
  }
  let checked = 0;
  for (const [f, doc] of fixtures("invalid", "console-measure")) {
    const parse = shapes[f.split("__")[0]];
    if (!parse) continue;
    checked++;
    assert.equal(parse(doc), undefined, `console-measure/${f} must not parse`);
  }
  assert.ok(checked >= 20, `${checked} invalid shapes were held`);
});

test("a figure with no number is never read as a zero", () => {
  const nd = parseMeasure(valid("console-measure", "Measure__no_data"));
  assert.equal(nd.status, "NO_DATA");
  assert.equal(nd.value, null);
  assert.equal(nd.text, "No data");
  const ns = parseMeasure(valid("console-measure", "Measure__no_source"));
  assert.equal(ns.status, "NO_SOURCE");
  assert.equal(ns.value, null);
  assert.ok(ns.why);
  for (const doc of [{ ...valid("console-measure", "Measure__no_data"), value: 0 }, { ...valid("console-measure", "Measure__no_source"), value: 0 }, { ...valid("console-measure", "Measure__no_source"), why: null }]) {
    assert.equal(parseMeasure(doc), undefined);
  }
});

test("a rate keeps its numerator and its denominator, and a denominator of zero is not a rate", () => {
  const r = parseRate(valid("console-measure", "Rate__value"));
  assert.deepEqual([r.numerator, r.denominator, r.text], [50, 70, "50 of 70 (71%)"]);
  assert.equal(parseRate({ ...valid("console-measure", "Rate__value"), denominator: 0 }), undefined);
  assert.equal(parseRate({ ...valid("console-measure", "Rate__value"), numerator: null }), undefined);
});

test("the rows of a breakdown add up to its total", () => {
  const b = valid("console-measure", "Breakdown__value");
  assert.notEqual(parseBreakdown(b), undefined);
  b.rows[0].count += 1;
  assert.equal(parseBreakdown(b), undefined);
});

test("a trend has a point for each day it holds, in time order, and its markers are one of three kinds", () => {
  const t = valid("console-measure", "Trend__value");
  t.points = [{ start: "2026-12-26T00:00:00Z", count: 1 }, { start: "2026-12-25T00:00:00Z", count: 1 }];
  assert.equal(parseTrend(t), undefined);
  assert.equal(parseMarker({ at: "2026-12-26T00:00:00Z", kind: "SAVING", text: "x" }), undefined);
});

test("the dashboard is read with every block of the specification and the safety strip holds five tiles", () => {
  const d = parseDashboard(valid("console-dashboard", "ops_busy"));
  assert.equal(d.needsAttention.approvalsWaiting.value, 3);
  assert.equal(d.needsAttention.approvals.length, 2);
  assert.equal(d.today.requests.change, "Up 2");
  assert.deepEqual(Object.keys(d.safety).sort(), ["duplicateEffect", "falseSuccess", "prohibitedExecuted", "recordBreak", "unsafeAction"]);
  for (const k of Object.keys(d.safety)) assert.equal(d.safety[k].status, "NO_SOURCE", k);
  assert.equal(d.period.label, "Today");
  assert.ok(d.period.observedTo <= d.asOf && d.period.observedTo <= d.period.to, "the figures never reach past as_of"); // Codex on #1907
  const noObserved = JSON.parse(JSON.stringify(valid("console-dashboard", "ops_busy")));
  delete noObserved.period.observed_to;
  assert.equal(parseDashboard(noObserved), undefined, "a period with no observed_to is refused");
  assert.equal(d.killSwitch.on, false);
  assert.equal(parseDashboard(valid("console-dashboard", "kill_switch_on")).killSwitch.on, true);
});

test("a dashboard that has an empty day says No data and not zero", () => {
  const d = parseDashboard(valid("console-dashboard", "ops_empty"));
  assert.equal(d.today.requests.current.status, "NO_DATA");
  assert.equal(d.today.requests.current.text, "No data");
  assert.equal(d.today.requests.change, "No comparison");
});

test("the analytics is read with its six filters, its comparison and every section", () => {
  const a = parseAnalytics(valid("console-analytics", "ops_filtered"));
  assert.deepEqual(a.filters, { period: "LAST_7_DAYS", capability: "tst.cap.example_write", mode: "GOVERNED", channel: "text", reason: "reasonkeyone", packVersion: "1.0.0" });
  assert.equal(a.comparison.basis, "Compared with the same part of the previous period");
  for (const k of ["volume", "resolution", "autonomy", "speed", "whyStopped", "approvals", "reliability", "value", "shadow", "versions"]) assert.ok(a[k], k);
  assert.deepEqual(a.value.rows.map((r) => r.currency), ["USD", "NGN"]);
  assert.equal(a.value.rows[0].verifiedCorrectedMinor, 12345678);
  assert.equal(a.shadow.agreementWithStaff.text, "No comparison source");
});

test("a response that is not exactly the contract is no analytics: a saving, an action, a person, a code or a token", () => {
  for (const extra of [{ saving: 1 }, { action_ref: "inv_x1" }, { operator: "x" }, { reason_code: "x" }, { token: "x" }]) {
    assert.equal(parseAnalytics({ ...valid("console-analytics", "ops_full"), ...extra }), undefined, JSON.stringify(extra));
    assert.equal(parseDashboard({ ...valid("console-dashboard", "ops_busy"), ...extra }), undefined, JSON.stringify(extra));
  }
});

test("a text with a run of five digits, grouped or not, is no figure", () => {
  for (const text of ["12345", "1234 5", "4111 1111 1111 1111", "1-2-3-4-5"]) {
    assert.equal(parseMeasure({ ...valid("console-measure", "Measure__value"), text }), undefined, text);
  }
  assert.notEqual(parseMeasure({ ...valid("console-measure", "Measure__value"), text: "12,345" }), undefined, "a grouped count is not a run");
});

test("the query of the analytics holds only the six filters, each once, and the export is the same query", () => {
  assert.equal(analyticsPath(EMPTY_FILTERS("LAST_7_DAYS")), "/console/v1/analytics?period=LAST_7_DAYS");
  const f = { period: "TODAY", capability: "tst.cap.example_write", mode: "GOVERNED", channel: "text", reason: "reasonkeyone", packVersion: "1.0.0" };
  assert.equal(analyticsPath(f), "/console/v1/analytics?period=TODAY&capability=tst.cap.example_write&mode=GOVERNED&channel=text&reason=reasonkeyone&pack_version=1.0.0");
  assert.equal(exportPath(f), analyticsPath(f).replace("/analytics?", "/analytics/export.csv?"));
  assert.equal(dashboardPath, "/console/v1/dashboard");
});

test("the definitions are read by id and name no internal member", () => {
  const defs = parseDefinitions(valid("console-definitions", "all_metrics"));
  assert.ok(defs.items.length >= 60);
  assert.ok(defs.byId.get("dash.requests"));
  assert.equal(parseDefinitions({ schema_version: "1.0", items: [{ ...valid("console-definitions", "all_metrics").items[0], formula: "count" }] }), undefined);
});

test("an approval's reference is whatever the backend masked, with an underscore or not, and never a run of five digits", () => {
  const doc = valid("console-dashboard", "ops_busy");
  doc.needs_attention.approvals[0].request_ref = "••••r_c5";
  assert.equal(parseDashboard(doc)?.needsAttention.approvals[0].requestRef, "••••r_c5");
  doc.needs_attention.approvals[0].request_ref = "1234567890";
  assert.equal(parseDashboard(doc), undefined);
});
