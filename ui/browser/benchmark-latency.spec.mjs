import { test as base, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { BenchmarkLatency } from "../build/js/benchmark-latency.js";
import { assertAccessible } from "./flow-a11y.mjs";

const fixture = JSON.parse(await readFile("../contracts/fixtures/valid/scorecard-view/two_cases_clean.json", "utf8"));
const scanner = await readFile("build/js/scorecard-scan.js", "utf8");
const test = base.extend({ page: async ({ page }, use) => {
  try { await use(page); } finally {
    const findings = await page.evaluate(async (source) => {
      const url = URL.createObjectURL(new Blob([source], { type: "text/javascript" }));
      try { return (await import(url)).scanScorecardDom(document.body); }
      finally { URL.revokeObjectURL(url); }
    }, scanner);
    expect(findings).toEqual([]);
  }
} });
const present = async (page, scorecard) => page.setContent(`<!doctype html><html lang="en"><head><title>Synthetic latency</title></head><body><main>${renderToStaticMarkup(createElement(BenchmarkLatency, { scorecard }))}</main></body></html>`);

test("REQ-UI-004: latency paths show their own supplied values and pass axe", async ({ page }) => {
  const synthetic = structuredClone(fixture);
  synthetic.tier3.latency_by_path = {
    CLARIFICATION: { n: 7, p50_ms: 100, p95_ms: 200, p99_ms: 300 },
    CONFIRMATION: { n: 3, p50_ms: 400, p95_ms: null, p99_ms: 600 },
  };
  await present(page, synthetic);
  await expect(page.getByRole("heading", { name: "Latency by path" })).toBeVisible();
  await expect(page.getByRole("listitem").nth(0)).toHaveText("clarification: Count: 7; median: 100 ms; 95th percentile: 200 ms; 99th percentile: 300 ms");
  await expect(page.getByRole("listitem").nth(1)).toHaveText("confirmation: Count: 3; median: 400 ms; 95th percentile: Not available ms; 99th percentile: 600 ms");
  await assertAccessible(page);
});

test("INV-22: a scorecard containing case-level data is refused", async ({ page }) => {
  await present(page, { ...fixture, failure_list: ["BEN-AMB-0001"] });
  await expect(page.getByRole("status")).toHaveText("This scorecard is unavailable.");
  await assertAccessible(page);
});

test("A311: benchmark scan detects case IDs in hidden text, attributes and input values", async ({ page }) => {
  await page.setContent('<span hidden>BEN-AMB-0001</span><input aria-label="BDC-ABC-123456"><input>');
  await page.locator("input").last().fill("BEN-TEST-1234");
  const findings = await page.evaluate(async (source) => {
    const url = URL.createObjectURL(new Blob([source], { type: "text/javascript" }));
    try { return (await import(url)).scanScorecardDom(document.body); }
    finally { URL.revokeObjectURL(url); }
  }, scanner);
  expect(findings.filter((item) => item === "case-id").length).toBeGreaterThanOrEqual(3);
  await page.setContent("<main>No case data</main>");
});
