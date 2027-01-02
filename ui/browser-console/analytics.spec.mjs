import { test, expect, assertAccessible, signInAs } from "./support.mjs";
import { readFileSync, mkdirSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-AUD-003; WCAG 2.2 AA; A1901 item 2, A1903, A1904): the analytics, in a real browser against the real console, the real database and the SYNTHETIC identity provider, over the
// SYNTHETIC set the harness plants. A figure with no source says so and never shows zero; a rate shows its numerator and denominator; money is one row for each currency; every chart has a title, a unit, the
// period and a table; the export is aggregates only. SYNTHETIC people, tenant and data.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const fixture = (name, file) => readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${file}.json`, import.meta.url), "utf8");
const dir = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");

const openAnalytics = async (page, person = "ops-person") => {
  await ctl("/seed-analytics");
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Analytics" }).click();
  await expect(page.getByRole("heading", { name: "Analytics", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Volume", level: 2 })).toBeVisible();
};
const tile = (page, name) => page.getByRole("group", { name, exact: true });
const figure = (page, name) => tile(page, name).locator(".console-figure");

test("the analytics has every section of the specification and the filters of the specification", async ({ page }) => {
  await openAnalytics(page);
  for (const h of ["Volume", "Resolution", "Autonomy", "Speed", "Why Noema stopped", "Approvals", "Reliability", "Value", "SHADOW", "Version changes"]) await expect(page.getByRole("heading", { name: h, level: 2 })).toBeVisible();
  const filters = page.getByRole("form", { name: "Filters" });
  for (const f of ["Period", "Capability", "Mode", "Channel", "Reason", "Pack version"]) await expect(filters.getByLabel(f, { exact: true })).toBeVisible();
  await expect(filters.getByLabel("Period")).toHaveValue("LAST_7_DAYS");
  await expect(page.getByText(/Compared with the same part of the previous period/u)).toBeVisible();
  await assertAccessible(page);
});

test("a figure that no stored fact can give says No source and why, and a rate never hides its denominator", async ({ page }) => {
  await openAnalytics(page);
  // the handoff rate has no source: a handoff counts only when its delivery was verified, and no delivery is stored
  await expect(figure(page, "Handoff rate")).toHaveText("No source");
  await expect(tile(page, "Handoff rate")).toContainText("No delivery is stored");
  await expect(figure(page, "Handoff rate")).not.toHaveText(/%|^0$/u);
  // the four rates are counted from the stored requirement and mode of each action (migration 0242): a figure is No data when no ended action is known to have needed a write, else both numbers it is made of; never a bare zero
  for (const name of ["Verified resolution rate", "Refusal rate", "Unknown-outcome rate", "Autonomy rate"]) {
    await expect(figure(page, name)).toHaveText(/^(No data|[0-9,]+ of [0-9,]+ \([0-9]+%\))$/u);
    await expect(tile(page, name)).not.toContainText("is not stored");
  }
  await expect(figure(page, "SHADOW: what Noema would have done")).toHaveText("No source");
  await expect(figure(page, "SHADOW: agreement with staff")).toHaveText("No comparison source");
  // a rate that has a source shows the two numbers it is made of
  const approved = figure(page, "Approvals approved");
  await expect(approved).toHaveText(/^(No data|[0-9,]+ of [0-9,]+ \([0-9]+%\))$/u);
});

test("money is one row for each currency and is never added", async ({ page }) => {
  await openAnalytics(page);
  const value = page.getByRole("region", { name: "Value" });
  const rows = value.getByRole("row");
  await expect(value.getByRole("rowheader", { name: "USD", exact: true })).toBeVisible();
  await expect(value.getByRole("rowheader", { name: "EUR", exact: true })).toBeVisible();
  await expect(value.getByText(/minor units/u).first()).toBeVisible();
  const cells = await rows.allInnerTexts();
  expect(cells.some((r) => /total/iu.test(r))).toBe(false);
  await expect(value.getByText("Other units (items, hours) are not money and are not shown here.")).toBeVisible();
  await expect(page.getByText(/saving|return on investment/iu)).toHaveCount(1); // only the sentence that says none is shown
});

test("every chart has a title, a unit, the period and a table, and the table says the same numbers", async ({ page }) => {
  await openAnalytics(page);
  const chart = page.getByRole("figure").filter({ hasText: "How requests ended" });
  await expect(chart).toBeVisible();
  await expect(chart.locator("figcaption")).toContainText(/How requests ended · requests · Last 7 days/u);
  const toggle = chart.getByRole("button", { name: "Show as a table" });
  await toggle.focus();
  await page.keyboard.press("Enter");
  await expect(chart.getByRole("button", { name: "Show as a chart" })).toHaveAttribute("aria-pressed", "true");
  const table = chart.getByRole("table");
  await expect(table.getByRole("columnheader")).toHaveText(["Label", "Count", "Share"]);
  const counts = (await table.getByRole("row").allInnerTexts()).slice(1).map((r) => Number(r.split("\t")[1].replace(/,/gu, "")));
  expect(counts.length).toBeGreaterThanOrEqual(3); // verified, handed off, refused, open ... of the planted set
  expect(counts.reduce((a, b) => a + b, 0)).toBeGreaterThanOrEqual(9);
  await assertAccessible(page);
});

test("the trend marks the version changes with numbers and words, not colour alone", async ({ page }) => {
  await openAnalytics(page);
  await page.getByLabel("Period").selectOption("LAST_30_DAYS");
  await expect(page.getByLabel("Period")).toHaveValue("LAST_30_DAYS");
  const chart = page.getByRole("figure").filter({ hasText: "Requests per day" });
  await expect(chart.locator("figcaption")).toContainText("Last 30 days");
  const marks = chart.getByRole("list", { name: "Changes marked on the chart" });
  if (await marks.count()) await expect(marks.getByRole("listitem").first()).toContainText(/changed/u);
  else await expect(chart.getByText("No pack, policy or mode change in this period.")).toBeVisible();
});

test("a filter asks the backend and the page follows; clearing them asks again", async ({ page }) => {
  await openAnalytics(page);
  const asked = [];
  page.on("request", (r) => { if (r.url().includes("/console/v1/analytics?")) asked.push(new URL(r.url()).search); });
  await page.getByLabel("Channel", { exact: true }).selectOption("proposal");
  await expect.poll(() => asked.some((q) => q.includes("channel=proposal"))).toBe(true);
  await expect(page.getByLabel("Channel", { exact: true })).toHaveValue("proposal");
  await page.getByLabel("Mode", { exact: true }).selectOption("GOVERNED");
  await expect.poll(() => asked.some((q) => q.includes("mode=GOVERNED") && q.includes("channel=proposal"))).toBe(true);
  await page.getByRole("button", { name: "Clear filters" }).click();
  await expect(page.getByLabel("Channel", { exact: true })).toHaveValue("");
  await expect.poll(() => asked.at(-1)).toBe("?period=LAST_7_DAYS");
  // a query the page did not build is refused by the backend before the database is asked
  const status = await page.evaluate(async () => (await fetch("/console/v1/analytics?action=inv_x1", { credentials: "same-origin" })).status);
  expect(status).toBe(400);
});

test("the export is the current view as CSV, aggregates only, with its definitions", async ({ page }) => {
  await openAnalytics(page);
  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("link", { name: "Export this view as CSV" }).click()]);
  expect(download.suggestedFilename()).toBe("noema-analytics.csv");
  const text = readFileSync(await download.path(), "utf8");
  expect(text.startsWith("# Noema console analytics export")).toBe(true);
  for (const needed of ["# aggregates only", "# SYNTHETIC", "# filters: period=LAST_7_DAYS", "# metric_id,name,definition", "metric_id,name,scope,row,value,numerator,denominator,text"]) expect(text).toContain(needed);
  for (const banned of ["inv_", "corr_", "cfr_", "rcp_", "dec_", "usr_", "hof_", "operator:", "ten_"]) expect(text).not.toContain(banned);
  expect(text).toMatch(/^ana\.how_ended,/mu);
  expect(text).toMatch(/^ana\.handoff_rate,Handoff rate,,,,,,No source$/mu); // a figure with no source is in the export as such, never as zero
  expect(text).toMatch(/^ana\.autonomy_rate,Autonomy rate,.*(No data|[0-9,]+ of [0-9,]+ \([0-9]+%\))$/mu); // a counted rate is in the export with its two numbers, or No data
});

test("an empty tenant says No data in every section and shows no zero it did not read", async ({ page }) => {
  await ctl("/seed-analytics");
  await page.route("**/console/v1/analytics?*", (route) => route.fulfill({ status: 200, contentType: "application/json", body: fixture("console-analytics", "ops_empty") }));
  await signInAs(page, "ops-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Analytics" }).click();
  await expect(page.getByRole("heading", { name: "Volume", level: 2 })).toBeVisible();
  await expect(figure(page, "Requests").first()).toHaveText("No data");
  for (const n of ["Approvals approved", "Approvals declined", "Approvals expired", "Stale evidence"]) await expect(figure(page, n)).toHaveText("No data");
  await expect(page.getByRole("figure")).toHaveCount(0); // a chart with no data is words, not an empty drawing
  await assertAccessible(page);
});

test("the analytics that cannot be loaded says so and loads again; a lost connection keeps the last page", async ({ page }) => {
  await ctl("/seed-analytics");
  await signInAs(page, "ops-person");
  await page.route("**/console/v1/analytics?*", (route) => route.fulfill({ status: 503, contentType: "application/json", body: "{}" }));
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Analytics" }).click();
  await expect(page.getByRole("heading", { name: "The analytics could not be loaded" })).toBeVisible();
  await page.unroute("**/console/v1/analytics?*");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Volume", level: 2 })).toBeVisible();
  await page.route("**/console/v1/analytics?*", (route) => route.abort());
  await expect(page.getByText(/This page is as of .* Live updates are lost\./u)).toBeVisible({ timeout: 15000 });
  await expect(page.getByRole("heading", { name: "Volume", level: 2 })).toBeVisible();
  await page.unroute("**/console/v1/analytics?*");
  await expect(page.getByText(/Live updates are lost\./u)).toHaveCount(0, { timeout: 15000 });
});

test("a role without the screen gets the one plain answer; audit may read and export", async ({ page }) => {
  await ctl("/seed-analytics");
  await signInAs(page, "approver-person");
  await page.goto("/analytics");
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
  for (const path of ["/console/v1/analytics", "/console/v1/analytics/export.csv", "/console/v1/definitions"]) {
    expect(await page.evaluate(async (p) => (await fetch(p, { credentials: "same-origin" })).status, path)).toBe(404);
  }
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "audit-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Analytics" }).click();
  await expect(page.getByRole("heading", { name: "Volume", level: 2 })).toBeVisible();
  expect(await page.evaluate(async () => (await fetch("/console/v1/analytics/export.csv?period=TODAY", { credentials: "same-origin" })).status)).toBe(200);
});

test("the analytics reflows to a tablet and a phone", async ({ page }) => {
  await openAnalytics(page);
  for (const [width, height] of [[820, 1180], [360, 740]]) {
    await page.setViewportSize({ width, height });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)).toBe(true);
  }
  await assertAccessible(page);
});

test.describe("screenshot", () => {
  test.use({ deviceScaleFactor: 2, viewport: { width: 1280, height: 800 } });
  test("the analytics, signed in as an operator, is captured at 2x", async ({ page }) => {
    mkdirSync(dir, { recursive: true });
    await openAnalytics(page);
    await page.screenshot({ path: `${dir}/console-analytics-ops-2x.png`, fullPage: true });
  });
});
