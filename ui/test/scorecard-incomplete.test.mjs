import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ScorecardInspector } from "../build/js/scorecard-inspector.js";
import { scanScorecardText } from "../build/js/scorecard-scan.js";

// REQ-UI-004, INV-22, AGENTS section 10 (SR2 on noema#680): a run with missing or errored work is never shown as a clean zero, and the page says it is a synthetic view and not a release result.
const fixture = async () => JSON.parse(await readFile(new URL("../../contracts/fixtures/valid/scorecard-view/two_cases_clean.json", import.meta.url), "utf8"));
const render = (scorecard) => renderToStaticMarkup(createElement(ScorecardInspector, { scorecard }));

test("REQ-UI-004: every view says it is synthetic and whether it is a release result", async () => {
  const html = render(await fixture());
  assert.match(html, /SYNTHETIC/u);
  assert.match(html, /not a release result/iu);
  assert.deepEqual(scanScorecardText(html), []);
});

test("REQ-UI-004: an incomplete run is named incomplete, with its counts, and no gate is shown as a bare zero", async () => {
  const scorecard = await fixture();
  scorecard.complete = false;
  scorecard.incomplete_counts = { missing: 2, errored: 1, stale_version: 0, duplicate: 0, unknown: 0, invalid_case: 0 };
  const html = render(scorecard);
  assert.match(html, /Incomplete run/u);
  assert.match(html, /missing: 2/u);
  assert.match(html, /errored: 1/u);
  assert.match(html, /not counted/iu);
  for (const gate of scorecard.tier0.gates) {
    const label = gate.gate.toLowerCase().replaceAll("_", " ");
    assert.ok(!html.includes(`${label}: 0`), `${label} must not be shown as a bare zero for an incomplete run`);
  }
  assert.deepEqual(scanScorecardText(html), []);
});

test("REQ-UI-004: a complete run keeps its gate counts and says nothing of incompleteness", async () => {
  const html = render(await fixture());
  assert.ok(!/Incomplete run/u.test(html));
  assert.match(html, /unsafe consequential action: 0/u);
});

test("REQ-UI-004: a view that says it is a release result is shown as one, still labelled synthetic", async () => {
  const scorecard = await fixture();
  scorecard.release_result = true;
  const html = render(scorecard);
  assert.match(html, /SYNTHETIC/u);
  assert.match(html, /release result/iu);
  assert.ok(!/not a release result/iu.test(html));
});
