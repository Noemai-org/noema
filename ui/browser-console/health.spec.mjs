import { test, expect, assertAccessible, signInAs } from "./support.mjs";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 console slice 6, screen 7 (REQ-UI-003, REQ-AUD-003, REQ-SEC-004; WCAG 2.2 AA; A1901 to A1906, A1903, AGENT-21): the System health screen, in a real browser against the real console, the real
// console_read login on a migrated database and the SYNTHETIC identity provider. Rows are seeded through the harness's control port (a qualification with its true bytes, a signed failover of the Record,
// an acknowledged receipt) and a spec tells its own from the others by their labels. The first test runs before this spec seeds anything and so sees `No data` for what only it seeds; the tables are immutable, so a row stays.
// SYNTHETIC people, tenant and data.

test.describe.configure({ mode: "serial" });

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const openHealth = async (page, person = "ops-person") => {
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Health", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Health", level: 1 })).toBeVisible();
};
const section = (page, title) => page.getByRole("region", { name: title });
const dir = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");

test.afterEach(async () => { await ctl("/killswitch?on=0"); });

test("before anything is stored the screen says No data, and what has no source says No source, and no zero is shown", async ({ page }) => {
  await openHealth(page);
  const connectors = section(page, "Connectors");
  await expect(connectors.getByText("No data", { exact: true }).first()).toBeVisible();
  await expect(connectors.getByText("No connector command has a stored qualification record.")).toBeVisible();
  await expect(connectors.getByText("Circuit state:")).toBeVisible();
  await expect(connectors.getByText("No source", { exact: true })).toBeVisible();
  const ai = section(page, "AI providers");
  await expect(ai.getByText("No data", { exact: true })).toBeVisible();
  await expect(ai.getByText("No failover has been recorded.")).toBeVisible();
  await expect(ai.getByText("No source", { exact: true })).toBeVisible();
  for (const [title, words] of [["Voice providers", "Voice is lab-only and nothing stores its health."], ["Delivery channels", "There is no delivery record yet, so nothing can be shown."],
    ["Alerts", "No alert is stored yet, so none can be shown."]]) {
    const s = section(page, title);
    await expect(s.getByText("No source", { exact: true })).toBeVisible();
    await expect(s.getByText(words)).toBeVisible();
    await expect(s.getByRole("table")).toHaveCount(0);
  }
  // the Record's two sections read the verifier's stored result: with none stored they say No data, never a zero result
  for (const [title, words] of [["Record verification", "No verification result is stored for this tenant yet."], ["Record anchoring", "No anchor check is stored for this tenant yet."]]) {
    const s = section(page, title);
    await expect(s.getByText("No data", { exact: true })).toBeVisible();
    await expect(s.getByText(words)).toBeVisible();
    await expect(s.getByText("No source", { exact: true })).toHaveCount(0);
    await expect(s.getByRole("table")).toHaveCount(0);
  }
  const body = await page.locator("main").innerText();
  expect(body).not.toMatch(/Failovers recorded: 0/u);
  expect(body).toMatch(/Failovers recorded: No data/u);
  // the screen says what is stored: the dashboard's set (planted once for every spec) holds acknowledged writes, so the line is a time; with none stored it is `No data`, and never a zero
  const stored = (await ctl("/truth", "GET")).receipts_all;
  expect(body).toMatch(stored > 0 ? /Latest acknowledged write: \d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} UTC/u : /Latest acknowledged write: No data/u);
  await assertAccessible(page);
});

test("the signing keys are shown by identity with their age and counts, and the keys that sign grants say No source; no key id or public key is on the page", async ({ page }) => {
  await openHealth(page);
  const keys = section(page, "Key status");
  const table = keys.getByRole("table", { name: "Signing keys by identity" });
  await expect(table).toBeVisible();
  await expect(table.getByRole("row").nth(1).getByText("Active", { exact: true })).toBeVisible();
  await expect(table.getByText(/ old$/u).first()).toBeVisible();
  await expect(keys.getByText("Grant and decision keys:")).toBeVisible();
  await expect(keys.getByText("The keys that sign grants and decisions are files today and have no stored record, so their state cannot be shown.")).toBeVisible();
  const html = (await page.content()).toLowerCase();
  for (const leak of ["ed25519", "key_id", "public_key", "core-execution", "sig_"]) expect(html).not.toContain(leak);
  await assertAccessible(page);
});

test("a stored qualification is Qualified until its window ends and Expired after, in words as well as colour", async ({ page }) => {
  const live = await ctl("/health-seed?what=connector&state=qualified");
  const old = await ctl("/health-seed?what=connector&state=expired");
  await openHealth(page);
  const table = section(page, "Connectors").getByRole("table", { name: "Connector commands with a stored qualification record" });
  const a = table.getByRole("row").filter({ hasText: live.connector });
  const b = table.getByRole("row").filter({ hasText: old.connector });
  await expect(a).toHaveCount(1);
  await expect(a.getByText("Qualified", { exact: true })).toBeVisible();
  await expect(a.getByText(live.command)).toBeVisible();
  await expect(a.getByText("Tier B")).toBeVisible();
  await expect(b.getByText("Expired", { exact: true })).toBeVisible();
  await expect(section(page, "Connectors").getByText("The core checks the signature of a record before it uses a tier; this page does not check the signature.")).toBeVisible();
  const html = await page.content();
  for (const leak of ["record_sha256", "sha256:", "demo.cap.h"]) expect(html).not.toContain(leak);
  await assertAccessible(page);
});

test("a failover the Record holds is counted with its time, from the Record and not from a log", async ({ page }) => {
  await ctl("/health-seed?what=failover");
  await openHealth(page);
  const ai = section(page, "AI providers");
  await expect(ai.getByText(/^Failovers recorded: [0-9]+, the latest at [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:]{8} UTC/u)).toBeVisible();
  await expect(ai.getByText("Failovers the Record holds for this tenant, and when the latest happened.")).toBeVisible();
  await expect(page.getByText("Numbers never come from logs.")).toBeVisible();
  const html = await page.content();
  for (const leak of ["alpha", "beta", "TIMEOUT", "PROVIDER_FAILOVER"]) expect(html).not.toContain(leak);
  await assertAccessible(page);
});

test("an acknowledged write shows its time and is never called verified", async ({ page }) => {
  await ctl("/health-seed?what=acknowledged");
  await openHealth(page);
  const connectors = section(page, "Connectors");
  await expect(connectors.getByText(/^Latest acknowledged write: [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:]{8} UTC/u)).toBeVisible();
  await expect(connectors.getByText("An acknowledgement is not the same as verified.")).toBeVisible();
  const text = (await page.locator("main").innerText()).toLowerCase();
  for (const bad of ["verified outcome", "succeeded", "success", "resolved"]) expect(text).not.toContain(bad);
});

test("the Record's newest stored verification result is said in words with its age, as what the check saw then and never as the Record being current", async ({ page }) => {
  await ctl("/health-seed?what=verification&state=clean");
  await openHealth(page);
  const v = section(page, "Record verification");
  await expect(v.getByText("The chain was checked and no break was found.")).toBeVisible();
  await expect(v.getByText("No break found", { exact: true })).toBeVisible();
  await expect(v.getByText(/^Last checked [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:]{8} UTC, .+ ago, over 42 events\. This is what the check saw then, not a statement that the Record is up to date\.$/u)).toBeVisible();
  const a = section(page, "Record anchoring");
  await expect(a.getByText("Every stored anchor matches the chain.")).toBeVisible();
  await expect(a.getByText("Matches", { exact: true })).toBeVisible();
  await expect(a.getByText(/^Anchors read: 2\. Findings: None\. Voided by a correction: None\. Newest anchor that matched: [0-9]{4}-[0-9]{2}-[0-9]{2} [0-9:]{8} UTC\.$/u)).toBeVisible();
  const html = await page.content();
  for (const leak of ["record_verification_result", "chain_outcome", "ten_aa"]) expect(html).not.toContain(leak);
  await assertAccessible(page);
});

test("a newer stored result with a break is shown as a break, in words as well as colour, and wins over the older clean one", async ({ page }) => {
  await ctl("/health-seed?what=verification&state=break");
  await openHealth(page);
  const v = section(page, "Record verification");
  await expect(v.getByText("The chain was checked and a break was found.")).toBeVisible();
  await expect(v.getByText("Break found", { exact: true })).toBeVisible();
  const a = section(page, "Record anchoring");
  await expect(a.getByText("At least one stored anchor does not match the chain.")).toBeVisible();
  await expect(a.getByText("Does not match", { exact: true })).toBeVisible();
  await expect(a.getByText(/^Anchors read: 1\. Findings: 1\. Voided by a correction: None\. No anchor matched\.$/u)).toBeVisible();
  await assertAccessible(page);
});

test("each section says how it is worked out, and the definition opens by keyboard", async ({ page }) => {
  await openHealth(page);
  const s = section(page, "Alerts");
  const summary = s.getByText("How this is worked out");
  await summary.focus();
  await page.keyboard.press("Enter");
  await expect(s.getByText("Open alerts.")).toBeVisible();
  await expect(page.locator("details.console-definition")).toHaveCount(8);
  await assertAccessible(page);
});

test("an auditor reads the screen and an approver has no Health link, and the one answer when it is asked for", async ({ page }) => {
  await openHealth(page, "audit-person");
  await expect(section(page, "Connectors")).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "approver-person");
  await expect(page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Health" })).toHaveCount(0);
  await page.goto("/health");
  await expect(page.getByText("This screen is not available to you.")).toBeVisible();
  const res = await page.request.get("/console/v1/health");
  expect(res.status()).toBe(404);
  const unknown = await page.request.get("/console/v1/nothing-here");
  expect((await res.json()).error.code).toBe((await unknown.json()).error.code);
});

test("the stored kill switch is shown on this screen too", async ({ page }) => {
  await openHealth(page);
  await ctl("/killswitch?on=1");
  await expect(page.getByRole("banner").getByText("Emergency stop: ON. Nothing new is sent.")).toBeVisible({ timeout: 15000 });
});

test("a screen that cannot be loaded says so and shows nothing, and a lost connection keeps the last verified screen and says so", async ({ page }) => {
  await openHealth(page);
  await page.route("**/console/v1/health", (route) => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: { code: "DEPENDENCY_UNAVAILABLE", message: "This is unavailable right now.", retryable: true, correlation_id: "corr_00" } }) }));
  await page.reload();
  await expect(page.getByRole("heading", { name: "System health could not be loaded" })).toBeVisible();
  await expect(page.getByRole("region", { name: "Connectors" })).toHaveCount(0);
  await assertAccessible(page);
  await page.unroute("**/console/v1/health");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(section(page, "Connectors")).toBeVisible();
  await page.route("**/console/v1/health", (route) => route.abort());
  await expect(page.getByRole("status").filter({ hasText: "Live updates are lost." })).toBeVisible({ timeout: 15000 });
  await expect(section(page, "Connectors")).toBeVisible(); // the last verified screen stays
  await page.unroute("**/console/v1/health");
});

test("the screen reflows at 320 CSS pixels without sideways scrolling and keeps its touch targets", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await openHealth(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1)).toBe(true);
  for (const summary of await page.locator("details.console-definition > summary").all()) {
    const box = await summary.boundingBox();
    expect(box.height).toBeGreaterThanOrEqual(44);
  }
  await assertAccessible(page);
});

test("the screen captured at 2x for the Founder", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await openHealth(page);
  mkdirSync(dir, { recursive: true });
  await page.screenshot({ path: `${dir}/console-health-ops-2x.png`, fullPage: true });
});
