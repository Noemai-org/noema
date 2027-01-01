import { test, expect, assertAccessible, signInAs } from "./support.mjs";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

// UI-08 slice 2 (REQ-UI-003, REQ-TRU-017, REQ-EXE-008, REQ-SEC-001; A2021 to A2025, A1905; WCAG 2.2 AA): the capabilities screen, the mode change and the emergency stop and its release, in a real
// browser against the real console, the REAL ops process over mutual TLS, the real control plane and Record, and the SYNTHETIC identity provider. Nothing is faked in the browser except the delay
// of a callback, which a spec adds on purpose. SYNTHETIC people, tenant and capability. The specs run in order: each leaves the emergency stop off.
test.describe.configure({ mode: "serial" });
test.use({ deviceScaleFactor: 2, viewport: { width: 1280, height: 800 } });
const shots = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");
mkdirSync(shots, { recursive: true });
const shot = (page, name) => page.screenshot({ path: `${shots}/${name}-2x.png`, fullPage: true });

const pickPerson = async (page, person) => page.getByRole("link", { name: person, exact: true }).click();
const csrfOf = async (page) => (await page.request.get("/console/v1/session")).headers()["x-noema-csrf"];

test("the capabilities screen shows what is set, what is in force, what holds it down, the evidence, the connector and the history", async ({ page }) => {
  await signInAs(page, "ops-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Capabilities" }).click();
  await expect(page.getByRole("heading", { name: "Capabilities", level: 1 })).toBeVisible();
  const card = page.getByRole("article", { name: "Example write" });
  await expect(card).toBeVisible();
  await expect(card.getByText("None set. This capability is inactive.")).toBeVisible();
  await expect(card.getByText("Not needed. A synthetic tenant needs no evidence record.")).toBeVisible();
  await expect(card.getByText("No connector")).toBeVisible();
  await expect(card.getByText("No earlier version.")).toBeHidden(); // the history is closed until it is opened
  await assertAccessible(page);
  await shot(page, "console-capabilities");
});

test("a mode is raised: preview, confirm, a fresh sign-in, and the screen then shows what the backend holds", async ({ page }) => {
  await signInAs(page, "ops-person");
  await page.goto("/capabilities");
  const card = page.getByRole("article", { name: "Example write" });
  await card.getByLabel("Change the mode to").selectOption("SHADOW");
  await expect(card.getByText("What this change would do")).toBeVisible();
  await expect(card.getByText("You will be asked to sign in again.")).toBeVisible();
  await expect(card.getByText("Raises the mode")).toBeVisible();
  await expect(card.getByText("Now: Off. In force: Off.")).toBeVisible();
  await expect(card.getByText("After: Shadow. In force: Shadow.")).toBeVisible();
  await assertAccessible(page);
  await shot(page, "console-mode-preview");
  await card.getByRole("button", { name: "Check again" }).click();
  await expect(card.getByText("What this change would do")).toBeVisible();
  await card.getByRole("button", { name: "Change the mode" }).click();
  await pickPerson(page, "ops-person"); // a fresh sign-in: the provider asks again
  await expect(page).toHaveURL(/\/capabilities$/u);
  const note = page.getByRole("status").filter({ hasText: "The mode was changed" });
  await expect(note).toContainText("Version 1 is now the setting, and Shadow is in force.");
  await expect(card.getByText("Shadow (version 1)")).toBeVisible();
  await expect(card.getByText(/by You$/u)).toBeVisible();
  await assertAccessible(page);
  await shot(page, "console-mode-changed");
  // the address was cleaned at once: a reload confirms nothing a second time
  await page.reload();
  await expect(page.getByRole("status").filter({ hasText: "The mode was changed" })).toHaveCount(0);
});

test("a lowering needs no fresh sign-in and the history keeps the version it replaced", async ({ page }) => {
  await signInAs(page, "ops-person");
  await page.goto("/capabilities");
  const card = page.getByRole("article", { name: "Example write" });
  await card.getByLabel("Change the mode to").selectOption("OFF");
  await expect(card.getByText("You will not be asked to sign in again.")).toBeVisible();
  await card.getByRole("button", { name: "Change the mode" }).click(); // the provider answers from the login it holds: no page
  await expect(page.getByRole("status").filter({ hasText: "The mode was changed" })).toContainText("Version 2 is now the setting, and Off is in force.");
  await card.getByText(/^History/u).click();
  await expect(card.getByRole("table", { name: /Earlier versions/u }).getByRole("row")).toHaveCount(2); // the header and version 1
  await assertAccessible(page);
});

test("the emergency stop: a question, no fresh sign-in, a stop that is shown as on, and its release with a fresh one", async ({ page }) => {
  await signInAs(page, "ops-person");
  const banner = page.getByRole("banner");
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
  await banner.getByRole("button", { name: "Stop Decurrent" }).click();
  const ask = banner.getByRole("group", { name: "Stop Decurrent" });
  await expect(ask).toContainText("A stop does not need a fresh sign-in.");
  await expect(ask.getByRole("button", { name: "Yes, stop Decurrent" })).toBeFocused();
  await assertAccessible(page);
  await shot(page, "console-stop-question");
  await ask.getByRole("button", { name: "Yes, stop Decurrent" }).click();
  await expect(page.getByRole("status").filter({ hasText: "Decurrent is stopped" })).toBeVisible();
  await expect(banner.getByText("Emergency stop: ON. Nothing new is sent.")).toBeVisible();
  await assertAccessible(page);
  await shot(page, "console-stopped");
  // with the stop on, a mode cannot be raised: refused before any sign-in
  await page.goto("/capabilities");
  const card = page.getByRole("article", { name: "Example write" });
  await card.getByLabel("Change the mode to").selectOption("ASSISTED");
  await expect(card.getByRole("alert").filter({ hasText: "The kill switch is on, so a mode cannot be raised" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Change the mode" })).toBeDisabled();
  await shot(page, "console-raise-refused");
  // the release asks for a fresh sign-in
  await banner.getByRole("button", { name: "Release Decurrent" }).click();
  await expect(banner.getByRole("group", { name: "Release Decurrent" })).toContainText("You will be asked to sign in again.");
  await shot(page, "console-release-question");
  await banner.getByRole("button", { name: "Yes, release Decurrent" }).click();
  await pickPerson(page, "ops-person");
  await expect(page.getByRole("status").filter({ hasText: "Decurrent is released" })).toContainText("Nothing that was held is sent again");
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
  await shot(page, "console-released");
});

test("a person whose sign-in the provider did not renew cannot release: the signed login time is what counts", async ({ page }) => {
  await signInAs(page, "stale-person");
  const banner = page.getByRole("banner");
  await banner.getByRole("button", { name: "Stop Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, stop Decurrent" }).click();
  await expect(banner.getByText("Emergency stop: ON. Nothing new is sent.")).toBeVisible();
  await banner.getByRole("button", { name: "Release Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, release Decurrent" }).click();
  await pickPerson(page, "stale-person"); // asked for a fresh login; the provider signs the old time
  const alert = page.getByRole("alert").filter({ hasText: "Not done." });
  await expect(alert).toContainText("That sign-in was not accepted. Nothing was changed.");
  await expect(banner.getByText("Emergency stop: ON. Nothing new is sent.")).toBeVisible();
  await shot(page, "console-release-refused-stale");
  // a person with a fresh sign-in releases it, so the next spec starts with the stop off
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "ops-person");
  await banner.getByRole("button", { name: "Release Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, release Decurrent" }).click();
  await pickPerson(page, "ops-person");
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
});

test("a wrong role gets the one plain answer and no control: an auditor reads and an approver has no capabilities", async ({ page }) => {
  await signInAs(page, "audit-person");
  await page.goto("/capabilities");
  await expect(page.getByRole("article", { name: "Example write" })).toBeVisible();
  await expect(page.getByText("Your sign-in does not allow changing it.")).toBeVisible();
  await expect(page.getByLabel("Change the mode to")).toHaveCount(0);
  await expect(page.getByRole("banner").getByRole("button", { name: /Stop Noema|Release Noema/u })).toHaveCount(0);
  const csrf = await csrfOf(page);
  const post = await page.request.post("/console/v1/actions", { headers: { "X-Noema-CSRF": csrf, Origin: new URL(page.url()).origin, "Content-Type": "application/json" }, data: { kind: "brake.engage" } });
  expect(post.status()).toBe(404);
  expect(await post.text()).toContain("This is unavailable.");
  await assertAccessible(page);
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "approver-person");
  await page.goto("/capabilities");
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
  expect((await page.request.get("/console/v1/capabilities")).status()).toBe(404);
});

test("a second confirmation, a reload of the return address and a forged return each do nothing", async ({ page }) => {
  await signInAs(page, "ops-person");
  const banner = page.getByRole("banner");
  await banner.getByRole("button", { name: "Stop Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, stop Decurrent" }).click();
  await expect(banner.getByText("Emergency stop: ON. Nothing new is sent.")).toBeVisible();
  const csrf = await csrfOf(page);
  const headers = { "X-Noema-CSRF": csrf, Origin: new URL(page.url()).origin, "Content-Type": "application/json" };
  expect((await page.request.post("/console/v1/actions/confirm", { headers, data: {} })).status()).toBe(404); // the action was confirmed once: a replay finds nothing
  await page.goto("/?action=ready&kind=brake.engage"); // a forged return: nothing is waiting
  const alert = page.getByRole("alert").filter({ hasText: "There is no action waiting to be confirmed. Nothing was changed." });
  await expect(alert).toBeVisible();
  await assertAccessible(page);
  await shot(page, "console-nothing-waiting");
  expect((await page.request.get("/console/v1/actions/callback?code=x&state=y", { maxRedirects: 0 })).status()).toBe(303);
  await banner.getByRole("button", { name: "Release Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, release Decurrent" }).click();
  await pickPerson(page, "ops-person");
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
});

test("the stop and the release work on a phone: 320 CSS pixels, touch targets of 44 pixels, nothing off the screen", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await signInAs(page, "ops-person");
  const stop = page.getByRole("banner").getByRole("button", { name: "Stop Decurrent" });
  await expect(stop).toBeVisible();
  expect((await stop.boundingBox()).height).toBeGreaterThanOrEqual(44);
  await stop.click();
  const yes = page.getByRole("button", { name: "Yes, stop Decurrent" });
  expect((await yes.boundingBox()).height).toBeGreaterThanOrEqual(44);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  await assertAccessible(page);
  await shot(page, "console-stop-phone");
  await page.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("banner").getByText("Emergency stop: off")).toBeVisible();
});
