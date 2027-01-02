import test from "node:test";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ScorecardInspector } from "../build/js/scorecard-inspector.js";
import { BenchmarkLatency } from "../build/js/benchmark-latency.js";

// UI-05 (the Architect's rulings of 31 Dec 2026, carry-over item 5; AGENT-13, AGENT-25): the benchmark pages say Decurrent and no screen says SYNTHETIC; no figure is printed as a run of five digits; every word comes
// from the copy file by key. The fixtures and the tests keep their own label.
const fixture = JSON.parse(await readFile(new URL("../../contracts/fixtures/valid/scorecard-view/two_cases_clean.json", import.meta.url), "utf8"));
const inspector = (scorecard) => renderToStaticMarkup(createElement(ScorecardInspector, { scorecard }));
const latency = (scorecard) => renderToStaticMarkup(createElement(BenchmarkLatency, { scorecard }));
const text = (html) => html.replace(/<[^>]*>/gu, "\u00a6");
const RUN = /\p{Nd}(?:[\s\u00a0.\-/_:,]*\p{Nd}){4}/u;

test("no benchmark screen says synthetic, and both carry the Brand part and a Decurrent title", () => {
  for (const html of [inspector(fixture), latency(fixture)]) {
    assert.doesNotMatch(html, /synthetic/iu);
    assert.match(html, /<title>[^<]*Decurrent<\/title>/u);
    assert.match(html, /class="ds-brand"[^>]*>.*class="ds-brand-name"[^>]*>Decurrent</u); // the shared Brand part (11B), not a copy of it
    assert.doesNotMatch(html, /noema/iu);
  }
});

test("0.776394 and 34500 ms are shown with no run of five digits, rounded the safe way", () => {
  const long = structuredClone(fixture);
  long.tier3.latency_by_path.CLARIFICATION = { n: 12000, p50_ms: 34500, p95_ms: 34500, p99_ms: 123456789 };
  for (const html of [inspector(long), latency(long)]) assert.doesNotMatch(text(html), RUN);
  assert.match(text(inspector(long)), /0\.777/u, "an upper bound is rounded up, never down");
  assert.match(text(latency(long)), /34\.5 s/u);
  assert.doesNotMatch(text(latency(long)), /34500/u);
});

test("the inspector and the latency panel hold no sentence of their own: the words are in scorecard-words.ts by key", async () => {
  for (const f of ["scorecard-inspector.ts", "benchmark-latency.ts"]) {
    const src = (await readFile(new URL(`../src/${f}`, import.meta.url), "utf8")).replace(/\/\/.*$/gmu, "");
    const sentences = [...src.matchAll(/"((?:[^"\\\n]|\\.)*)"/gu)].map((m) => m[1]).filter((s) => /^[A-Z]/u.test(s) && /[a-z]/u.test(s) && /\s/u.test(s));
    assert.deepEqual(sentences, [], f);
  }
  assert.ok((await readdir(new URL("../src/", import.meta.url))).includes("scorecard-words.ts"));
});

test("the counts of an incomplete run are bucketed too: no run of five digits is printed", () => {
  const big = structuredClone(fixture);
  big.complete = false;
  big.release_result = false;
  big.incomplete_counts = { missing: 12345, errored: 23456, stale_version: 34567, duplicate: 45678, unknown: 56789, invalid_case: 67890 };
  const html = inspector(big);
  assert.match(text(html), /Incomplete run/u, "the fixture is shown as incomplete");
  assert.doesNotMatch(text(html), RUN);
  assert.doesNotMatch(text(html), /12345|23456|34567|45678|56789|67890/u);
});

// R27-era review (SR on noema#680, scorecard-inspector.ts:28): the six labels of an incomplete run are words of the copy file, not literals of the screen. The inspector prints each from SCORECARD_WORDS.
test("the six labels of an incomplete run come from the copy file", async () => {
  const { SCORECARD_WORDS } = await import("../build/js/scorecard-words.js");
  const keys = ["MISSING", "ERRORED", "STALE_VERSION", "DUPLICATE", "UNKNOWN_COUNT", "INVALID_CASE"];
  for (const k of keys) assert.ok(typeof SCORECARD_WORDS[k] === "string" && SCORECARD_WORDS[k].length > 0, `SCORECARD_WORDS.${k} is not a word`);
  const big = structuredClone(fixture);
  big.complete = false;
  big.release_result = false;
  big.incomplete_counts = { missing: 1, errored: 2, stale_version: 3, duplicate: 4, unknown: 5, invalid_case: 6 };
  const shown = text(inspector(big));
  for (const k of keys) assert.ok(shown.includes(SCORECARD_WORDS[k]), `${k} is not printed from the copy file`);
  const src = (await import("node:fs")).readFileSync(new URL("../src/scorecard-inspector.ts", import.meta.url), "utf8");
  for (const literal of ["missing: ", "errored: ", "stale version: ", "duplicate: ", "unknown: ", "invalid: "]) assert.ok(!src.includes(literal), `the screen holds the literal ${JSON.stringify(literal)}`);
});
