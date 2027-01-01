import { test, expect, assertAccessible, signInAs } from "./support.mjs";
import { readFileSync, mkdirSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 CONSOLE-5 (REQ-UI-003, REQ-SEC-004, REQ-AUD-003; WCAG 2.2 AA; A1901 item 1, A1903, A1905): the dashboard, in a real browser against the real console, the real database and the SYNTHETIC identity provider.
// The harness plants a SYNTHETIC set (open, unknown, expired and answered-without-an-action actions, approvals, handoffs, two currencies and another tenant's) and answers, by queries of its own over the stored
// tables, what the page must say; the page is held to it. SYNTHETIC people, tenant and data.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const fixture = (name, file) => readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${file}.json`, import.meta.url), "utf8");
const grouped = (n) => n.toLocaleString("en-US");
const dir = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");

const openDashboard = async (page, person = "ops-person") => {
  await ctl("/seed-analytics");
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Needs attention", level: 2 })).toBeVisible();
};
const tile = (page, name) => page.getByRole("group", { name, exact: true });
const figure = (page, name) => tile(page, name).locator(".console-figure");

test("the dashboard has every block of the specification, and each figure equals the stored records", async ({ page }) => {
  await openDashboard(page);
  const truth = await ctl("/truth", "GET");
  for (const h of ["Needs attention", "Today against the same part of the previous period", "Safety", "Capabilities by mode", "Connectors"]) await expect(page.getByRole("heading", { name: h, level: 2 })).toBeVisible();
  // approvals waiting: the number of requests with no answer and not yet expired, soonest expiry first
  expect(truth.approvals_waiting).toBeGreaterThanOrEqual(1);
  await expect(figure(page, "Approvals waiting")).toHaveText(grouped(truth.approvals_waiting));
  await expect(page.getByRole("list", { name: "The approvals waiting, soonest expiry first" }).getByRole("listitem").first()).toContainText("expires in");
  // requests today: the count of the actions the Record says were requested today, or `No data` when nothing was
  await expect(figure(page, "Requests").first()).toHaveText(truth.requests_today > 0 ? grouped(truth.requests_today) : "No data");
  if (truth.unknown_open > 0) await expect(figure(page, "Unknown outcomes, open")).toHaveText(grouped(truth.unknown_open));
  // the safety strip: each tile its count or "No source", never a zero it did not read
  for (const name of ["False success", "Duplicate effect", "Unsafe action", "Prohibited action executed", "Record break"]) {
    await expect(figure(page, name)).toHaveText("No source");
    await expect(tile(page, name)).toContainText(/\w/u);
    await expect(figure(page, name)).not.toHaveText(/^0$/u);
  }
  await expect(figure(page, "Open alerts")).toHaveText("No source");
  await expect(page.getByText("Circuit state").first()).toBeVisible();
  // every screen carries the tenant, the badge, the switch, the time and the live notice slot
  const banner = page.getByRole("banner");
  for (const t of ["Synthetic tenant A", "SYNTHETIC", "Emergency stop: off"]) await expect(banner.getByText(t, { exact: true })).toBeVisible();
  await expect(banner.getByText(/^As of /u)).toBeVisible();
  await assertAccessible(page);
});

test("a figure links to its definition and the definition page opens at it, by keyboard", async ({ page }) => {
  await openDashboard(page);
  const link = tile(page, "Approvals waiting").getByRole("link", { name: "Definition of Approvals waiting" });
  await link.focus();
  await expect(link).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/\/definitions#dash\.approvals_waiting$/u);
  await expect(page.getByRole("heading", { name: "Definitions", level: 1 })).toBeVisible();
  const term = page.locator("[id='dash.approvals_waiting']");
  await expect(term).toBeFocused();
  await expect(term).toHaveText("Approvals waiting");
  await expect(page.getByText("Approval requests with no answer and not yet expired")).toBeVisible();
  const body = await page.content();
  for (const leak of ["confirmation_request", "outcome_verdict", "decision_record"]) expect(body).not.toContain(leak); // no table name is ever served
  await assertAccessible(page);
});

test("an empty day says No data and never zero, and no comparison where one side is missing", async ({ page }) => {
  await ctl("/seed-analytics");
  await page.route("**/console/v1/dashboard", (route) => route.fulfill({ status: 200, contentType: "application/json", body: fixture("console-dashboard", "ops_empty") }));
  await signInAs(page, "ops-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(figure(page, "Requests").first()).toHaveText("No data");
  await expect(page.getByText("Before: No data. No comparison.").first()).toBeVisible();
  for (const n of ["Verified resolutions", "Handoffs", "Refusals", "Unknown outcomes"]) await expect(figure(page, n)).toHaveText("No data");
  await expect(page.getByText("No setting")).toHaveCount(0);
  await assertAccessible(page);
});

test("the dashboard that cannot be loaded says so, shows nothing, and loads again", async ({ page }) => {
  await ctl("/seed-analytics");
  await signInAs(page, "ops-person");
  await page.route("**/console/v1/dashboard", (route) => route.fulfill({ status: 503, contentType: "application/json", body: "{}" }));
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("heading", { name: "The dashboard could not be loaded" })).toBeVisible();
  await expect(page.getByText("Nothing is shown, because nothing could be verified.")).toBeVisible();
  await expect(page.getByRole("group", { name: "Approvals waiting" })).toHaveCount(0);
  await assertAccessible(page);
  await page.unroute("**/console/v1/dashboard");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("heading", { name: "Needs attention", level: 2 })).toBeVisible();
});

test("a lost connection keeps the last verified dashboard and says so, then clears", async ({ page }) => {
  await openDashboard(page);
  const before = await figure(page, "Approvals waiting").innerText();
  await page.route("**/console/v1/dashboard", (route) => route.abort());
  await expect(page.getByText(/This page is as of .* Live updates are lost\./u)).toBeVisible({ timeout: 15000 });
  await expect(figure(page, "Approvals waiting")).toHaveText(before); // the last verified page stays
  await page.unroute("**/console/v1/dashboard");
  await expect(page.getByText(/Live updates are lost\./u)).toHaveCount(0, { timeout: 15000 });
});

test("a role without the screen gets the one plain answer and no link; audit may read it", async ({ page }) => {
  await ctl("/seed-analytics");
  await signInAs(page, "approver-person");
  await expect(page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" })).toHaveCount(0);
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
  const status = await page.evaluate(async () => (await fetch("/console/v1/dashboard", { credentials: "same-origin" })).status);
  expect(status).toBe(404); // the screen's data is the same answer as a path that does not exist
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "audit-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("heading", { name: "Needs attention", level: 2 })).toBeVisible();
});

test("the dashboard reflows to a phone without sideways scrolling and keeps the emergency stop in reach", async ({ page }) => {
  await openDashboard(page);
  await page.setViewportSize({ width: 360, height: 740 });
  await expect(page.getByRole("button", { name: "Stop Decurrent" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
  await assertAccessible(page);
});

test.describe("screenshot", () => {
  test.use({ deviceScaleFactor: 2, viewport: { width: 1280, height: 800 } });
  test("the dashboard, signed in as an operator, is captured at 2x", async ({ page }) => {
    mkdirSync(dir, { recursive: true });
    await openDashboard(page);
    await page.screenshot({ path: `${dir}/console-dashboard-ops-2x.png`, fullPage: true });
  });
});
