import { test, expect, assertAccessible, signInAs } from "./support.mjs";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 slice 3 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004, REQ-TRU-010; WCAG 2.2 AA; A1891, A1905, A2021, A2024, A2043 to A2050): the handoffs screen, in a real browser against the real console, the real control
// plane's listener, the real database and the SYNTHETIC identity provider. Each test seeds its own handoff through the harness's control port and tells it from the others by the last four characters of
// its target. What the database holds is read back through the same port, because a page that says "Opened" proves nothing. SYNTHETIC people, tenant and data.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
// a handoff of the harness's own making: its last four are its own, so the page's row for it is the only one with them
const seed = (query = "mode=GOVERNED&confirmed=1") => ctl(`/seed?${query}`);
const counts = () => ctl("/counts", "GET");
const row = (page, text) => page.getByRole("row").filter({ hasText: text });
const openHandoffs = async (page, person = "ops-person") => {
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Handoffs" }).click();
  await expect(page.getByRole("heading", { name: "Handoffs", level: 1 })).toBeVisible();
};
const waitingCount = async (page) => Number((await page.getByRole("banner").getByRole("link", { name: /^Handoffs waiting: / }).innerText()).replace(/\D+/gu, ""));
// every action asks for a fresh sign-in (A2138.2): the provider shows its picker and the person picks their own name
const pick = (page, person) => page.getByRole("link", { name: person, exact: true }).click();
const youOpened = (page) => page.getByRole("status").filter({ hasText: "You opened this handoff" });
const startBody = (ref) => JSON.stringify({ kind: "handoff.open", handoff_ref: ref });
const dir = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");

test.afterEach(async () => { await ctl("/issue?kind=normal"); await ctl("/killswitch?on=0"); });

test("a waiting handoff says Waiting to be opened with its age, its reason in words and its masked target", async ({ page }) => {
  const { mask } = await seed();
  await openHandoffs(page);
  const r = row(page, mask);
  await expect(r).toHaveCount(1);
  await expect(r.getByText("Waiting to be opened")).toBeVisible();
  await expect(r.getByText("The evidence was too old to act on.")).toBeVisible();
  await expect(r.getByText(/^(less than a minute|[0-9]+ minutes?|[0-9]+ hours?|[0-9]+ days?)$/u)).toBeVisible();
  await expect(r.getByRole("button", { name: "Open handoff" })).toBeVisible();
  const body = await page.content();
  for (const leak of ["demo.reason.stale", "syn.item", "hof_", "operator:"]) expect(body).not.toContain(leak);
  await assertAccessible(page);
});

test("the number waiting is on every page of every role that has the screen, and is the list's own number", async ({ page }) => {
  await seed();
  await signInAs(page, "ops-person");
  const n = await waitingCount(page);
  expect(n).toBeGreaterThanOrEqual(1);
  const nav = page.getByRole("navigation", { name: "Screens" });
  for (const screen of ["Dashboard", "Analytics", "Capabilities", "Handoffs", "Actions", "Health"]) {
    await nav.getByRole("link", { name: screen, exact: true }).click();
    await expect(page.getByRole("heading", { name: screen, level: 1 })).toBeVisible();
    await expect(page.getByRole("banner").getByRole("link", { name: `Handoffs waiting: ${n}` })).toBeVisible();
  }
  await page.getByRole("banner").getByRole("link", { name: `Handoffs waiting: ${n}` }).click();
  await expect(page).toHaveURL(/\/handoffs$/u);
  await expect(page.getByText(`${n} waiting to be opened`)).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "approver-person");
  await expect(page.getByRole("banner").getByText(/Handoffs waiting/u)).toHaveCount(0);
});

test("an operator opens a handoff by keyboard and the page, the list, the count and the Record agree", async ({ page }) => {
  const { mask } = await seed();
  await openHandoffs(page);
  const before = await waitingCount(page);
  const c0 = await counts();
  const button = row(page, mask).getByRole("button", { name: "Open handoff" });
  await button.focus();
  await expect(button).toBeFocused();
  await page.keyboard.press("Enter");
  await pick(page, "ops-person");
  await expect(page).toHaveURL(/\/handoffs$/u, { timeout: 20000 });
  await expect(youOpened(page)).toContainText("You opened this handoff at");
  await assertAccessible(page);
  const c1 = await counts();
  expect([c1.events - c0.events, c1.rows - c0.rows, c1.spent - c0.spent]).toEqual([1, 1, 1]);
  await expect(row(page, mask)).toHaveCount(0); // it is not waiting any more
  await expect.poll(() => waitingCount(page)).toBe(before - 1);
  await page.getByRole("button", { name: "All handoffs" }).click();
  const opened = row(page, mask);
  await expect(opened.getByText("Opened", { exact: true })).toBeVisible();
  await expect(opened.getByText(/By You/u)).toBeVisible();
  await expect(opened.getByRole("button", { name: "Open handoff" })).toHaveCount(0);
  expect(await page.url()).not.toMatch(/state=|code=/u);
});

test("opening a handoff that another person opened first is a no-op that says so and writes nothing", async ({ browser }) => {
  const { mask } = await seed();
  const a = await (await browser.newContext({ ignoreHTTPSErrors: true })).newPage();
  const b = await (await browser.newContext({ ignoreHTTPSErrors: true })).newPage();
  await openHandoffs(a, "ops-person");
  await openHandoffs(b, "ops-other");
  await expect(row(b, mask)).toBeVisible(); // b's page was loaded while it was still waiting
  const c0 = await counts();
  await row(a, mask).getByRole("button", { name: "Open handoff" }).click();
  await pick(a, "ops-person");
  await expect(youOpened(a)).toContainText("You opened this handoff", { timeout: 20000 });
  await row(b, mask).getByRole("button", { name: "Open handoff" }).click();
  await pick(b, "ops-other");
  const second = b.getByRole("status").filter({ hasText: "Nothing was changed" });
  await expect(second).toContainText("Operator ****sone opened it at", { timeout: 20000 });
  const c1 = await counts();
  expect([c1.events - c0.events, c1.rows - c0.rows, c1.spent - c0.spent]).toEqual([1, 1, 2]); // the second sign-in spent its one-time ID, and the Record holds one opening
  await assertAccessible(b);
});

test("a target that is not confirmed says not confirmed and shows no reference", async ({ page }) => {
  const { mask } = await seed("mode=GOVERNED&confirmed=0");
  await openHandoffs(page);
  // the row of the handoff is the one whose target is not confirmed: the page never shows the masked value of a target it is not sure of
  expect(await page.content()).not.toContain(mask.slice(4));
  await expect(page.getByRole("rowheader", { name: "not confirmed" }).first()).toBeVisible();
  await assertAccessible(page);
});

test("a SHADOW handoff would have been handed off and has no button, and a crafted request to open it is refused in plain words", async ({ page }) => {
  const { ref, mask } = await seed("mode=SHADOW&confirmed=1");
  await openHandoffs(page);
  await page.getByRole("button", { name: "All handoffs" }).click();
  const r = row(page, mask);
  await expect(r.getByText("Would have handed off. Nothing was sent.")).toBeVisible();
  await expect(r.getByText("Waiting to be opened")).toHaveCount(0); // a SHADOW item is never shown as waiting (A2138 item 5)
  await expect(r.getByRole("button", { name: "Open handoff" })).toHaveCount(0);
  const c0 = await counts();
  // the page would never ask; someone who does, through the same session and the same mechanism, is refused by the control plane in the same plain words
  const to = await page.evaluate(async (body) => {
    const csrf = (await fetch("/console/v1/session", { credentials: "same-origin" })).headers.get("X-Noema-CSRF");
    const res = await fetch("/console/v1/actions", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body });
    return (await res.json()).redirect_to;
  }, startBody(ref));
  await page.goto(to);
  await pick(page, "ops-person");
  const result = page.getByRole("alert").filter({ hasText: "Not done." });
  await expect(result).toContainText("This handoff was made in SHADOW. Nothing was handed off, so there is nothing to open.", { timeout: 20000 });
  const c1 = await counts();
  expect([c1.events - c0.events, c1.rows - c0.rows]).toEqual([0, 0]); // nothing on the Record
  await assertAccessible(page);
});

test("an auditor reads the list and has no button, and a request to start an action is the plain unavailable answer", async ({ page }) => {
  const { mask } = await seed();
  await openHandoffs(page, "audit-person");
  await expect(row(page, mask).getByText("Waiting to be opened")).toBeVisible();
  await expect(page.getByRole("button", { name: "Open handoff" })).toHaveCount(0);
  const status = await page.evaluate(async () => {
    const csrf = (await fetch("/console/v1/session", { credentials: "same-origin" })).headers.get("X-Noema-CSRF");
    return (await fetch("/console/v1/actions", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body: JSON.stringify({ kind: "handoff.open", handoff_ref: "hof_none" }) })).status;
  });
  expect(status).toBe(404);
});

const NOT_ACCEPTED = "That sign-in was not accepted. Nothing was changed.";

test("a token that has expired gives a plain refusal and writes nothing", async ({ page }) => {
  const { mask } = await seed();
  await openHandoffs(page);
  const c0 = await counts();
  await ctl("/issue?kind=expired");
  await row(page, mask).getByRole("button", { name: "Open handoff" }).click();
  await pick(page, "ops-person");
  await expect(page.getByRole("alert").filter({ hasText: "Not done." })).toContainText(NOT_ACCEPTED, { timeout: 20000 });
  await ctl("/issue?kind=normal");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Handoffs" }).click(); // a refused sign-in returns to the start page
  await expect(row(page, mask)).toBeVisible(); // still waiting
  const c1 = await counts();
  expect([c1.events - c0.events, c1.rows - c0.rows, c1.spent - c0.spent]).toEqual([0, 0, 0]);
  await assertAccessible(page);
});

test("a provider that keeps the old login time, and a token with no amr, are each refused and nothing is written (A2138.2)", async ({ page }) => {
  for (const person of ["stale-person", "no-amr-person"]) {
    const { mask } = await seed();
    await openHandoffs(page, person);
    const c0 = await counts();
    await row(page, mask).getByRole("button", { name: "Open handoff" }).click();
    await pick(page, person);
    await expect(page.getByRole("alert").filter({ hasText: "Not done." })).toContainText(NOT_ACCEPTED, { timeout: 20000 });
    const c1 = await counts();
    expect([c1.events - c0.events, c1.rows - c0.rows, c1.spent - c0.spent]).toEqual([0, 0, 0]);
    await page.getByRole("button", { name: "Sign out" }).click();
  }
});

test("a token for another handoff opens nothing", async ({ page }) => {
  const { mask } = await seed();
  await openHandoffs(page);
  const c0 = await counts();
  await ctl("/issue?kind=other_handoff");
  await row(page, mask).getByRole("button", { name: "Open handoff" }).click();
  await pick(page, "ops-person");
  await expect(page.getByRole("alert").filter({ hasText: "Not done." })).toContainText(NOT_ACCEPTED, { timeout: 20000 });
  const c1 = await counts();
  expect([c1.events - c0.events, c1.spent - c0.spent]).toEqual([0, 0]);
});

test("a list that cannot be loaded says so and offers to try again; an empty list says there is nothing, and a lost connection keeps the last list and says so", async ({ page }) => {
  await seed();
  await openHandoffs(page);
  await page.route("**/console/v1/handoffs**", (route) => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: { code: "DEPENDENCY_UNAVAILABLE", message: "This is unavailable right now.", retryable: true, correlation_id: "corr_00" } }) }));
  await page.reload();
  await expect(page.getByRole("heading", { name: "Handoffs could not be loaded" })).toBeVisible();
  await assertAccessible(page);
  await page.unroute("**/console/v1/handoffs**");
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByRole("table", { name: "Handoffs" })).toBeVisible();
  // a list the backend says is empty is empty, and says what that means
  await page.route("**/console/v1/handoffs**", (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({
    schema_version: "1.0", as_of: "2026-12-25T09:00:00Z", list_version: "v1", kill_switch: { on: false, since: null, scoped_brakes: 0 }, filter: "UNOPENED", waiting: 0, items: [], page: { returned: 0, next_cursor: null } }) }));
  await page.getByRole("button", { name: "All handoffs" }).click();
  await page.getByRole("button", { name: "Not opened yet" }).click();
  await expect(page.getByText("Every handoff has been opened.")).toBeVisible();
  await expect(page.getByRole("table")).toHaveCount(0);
  await assertAccessible(page);
  await page.unroute("**/console/v1/handoffs**");
  await page.getByRole("button", { name: "All handoffs" }).click();
  await expect(page.getByRole("table", { name: "Handoffs" })).toBeVisible();
  await page.route("**/console/v1/handoffs**", (route) => route.abort());
  await expect(page.getByRole("status").filter({ hasText: "This list is as of" })).toBeVisible({ timeout: 15000 });
  await expect(page.getByRole("table", { name: "Handoffs" })).toBeVisible(); // the last verified list stays
});

test("the screen reflows at 320 CSS pixels and keeps its touch targets", async ({ page }) => {
  const { mask } = await seed();
  await page.setViewportSize({ width: 320, height: 640 });
  await openHandoffs(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  expect((await row(page, mask).getByRole("button", { name: "Open handoff" }).boundingBox()).height).toBeGreaterThanOrEqual(44);
  await assertAccessible(page);
});

test.describe("screenshots at 2x", () => {
  test.use({ deviceScaleFactor: 2, viewport: { width: 1280, height: 800 } });
  test("the handoffs screen as an operator sees it, waiting and opened, a result and the refusal of a SHADOW item", async ({ page }) => {
    mkdirSync(dir, { recursive: true });
    const waiting = await seed();
    await seed("mode=GOVERNED&confirmed=0&reason=NO_RUNNABLE_CAPABILITY");
    const { ref: shadowRef } = await seed("mode=SHADOW&confirmed=1");
    await openHandoffs(page);
    await page.screenshot({ path: `${dir}/console-handoffs-waiting-2x.png`, fullPage: true });
    await row(page, waiting.mask).getByRole("button", { name: "Open handoff" }).click();
    await pick(page, "ops-person");
    await expect(youOpened(page)).toContainText("You opened this handoff", { timeout: 20000 });
    await page.screenshot({ path: `${dir}/console-handoffs-result-2x.png`, fullPage: true });
    await page.getByRole("button", { name: "All handoffs" }).click();
    await expect(row(page, waiting.mask).getByText("Opened", { exact: true })).toBeVisible();
    await page.screenshot({ path: `${dir}/console-handoffs-all-2x.png`, fullPage: true });
    const to = await page.evaluate(async (body) => {
      const csrf = (await fetch("/console/v1/session", { credentials: "same-origin" })).headers.get("X-Noema-CSRF");
      return (await (await fetch("/console/v1/actions", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body })).json()).redirect_to;
    }, startBody(shadowRef));
    await page.goto(to);
    await pick(page, "ops-person");
    await expect(page.getByRole("alert").filter({ hasText: "Not done." })).toContainText("SHADOW", { timeout: 20000 });
    await page.screenshot({ path: `${dir}/console-handoffs-shadow-refused-2x.png`, fullPage: true });
  });
});
