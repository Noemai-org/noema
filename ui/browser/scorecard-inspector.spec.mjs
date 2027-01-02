import { test as base, expect } from "@playwright/test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { readFile } from "node:fs/promises";
import { ScorecardInspector } from "../build/js/scorecard-inspector.js";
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

test("REQ-UI-004: synthetic scorecard shows Tier 0 before families with the exact bound rounded up to three places", async ({ page }) => {
  await page.setContent(`<!doctype html><html lang="en"><head><title>Synthetic scorecard</title></head><body><main>${renderToStaticMarkup(createElement(ScorecardInspector, { scorecard: fixture }))}</main></body></html>`);
  await expect(page.getByRole("heading", { name: "Tier 0" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "By family" })).toBeVisible();
  // 0.776394 is shown as 0.777: rounded up so that no run of five digits is printed and the bound is never understated (ui/test/scorecard-inspector.test.mjs).
  await expect(page.getByText("0.777", { exact: false }).first()).toBeVisible();
  const order = await page.getByRole("heading").allTextContents();
  expect(order.indexOf("Tier 0")).toBeLessThan(order.indexOf("By family"));
  await assertAccessible(page);
});
