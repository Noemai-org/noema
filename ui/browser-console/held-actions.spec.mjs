import { readFile } from "node:fs/promises";
import { test, expect, assertAccessible, signInAs } from "./support.mjs";

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017; INV-04, INV-07, INV-12, AGENT-13; WCAG 2.2 AA; the Steward's O9 of docs#485; A2305, A2381): the actions screen's held-action panel and its popup in a real
// browser, against the real console and its database for everything that exists (the sign-in, the actions list, the one action).
//
// WHAT IS INTERCEPTED, AND WHY. The stack has no writer of a hold yet (Trust's writer needs the hold ceiling, a Founder value, and the reason-code list, O7; status/UI-08.md), so the real console has no hold to
// serve even though its routes are wired (a decision is taken through the sign-in for it, A2305). These specs answer from the contracts' own fixtures with page.route: the hold (`GET .../hold`), the start of
// a decision (`POST .../hold/start`), the identity provider's address (the browser is sent there; the specs answer it with the redirect back that a provider gives) and the confirmation after the return
// (`POST /console/v1/actions/confirm`). They read the body the page sent. Nothing else is faked. The contract fixtures are the answers the backend is bound to give, so what is tested is the page: what it draws
// for each state, what it offers, what it sends, where it goes and what it never shows. When a hold can be seeded the interception goes and the specs read the seed. The real chain (the console, the provider's
// token for the exact decision, the control plane and the database) is tested in services/core/console/app/held_e2e_test.go.
//
// NOT RUN: this machine has no browser and no Docker. The specs are written against the harness of the other specs of this folder (support.mjs, action-items.spec.mjs) and are run by CI (`npm run test:console`).
// SYNTHETIC.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const fixture = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/console-held-action/${name}.json`, import.meta.url), "utf8"));
const startFixture = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/console-held-start/${name}.json`, import.meta.url), "utf8"));
const answerFixture = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/console-held-result.v2/${name}.json`, import.meta.url), "utf8"));
const ACTION = "inv_a1b2c3";

/**
 * Answers the hold of whatever action is opened from the fixture `doc` (with that action's own reference), the start of a decision from `start` (the redirect of a fresh sign-in by default), the provider's
 * address with the redirect back to the actions screen, and the confirmation after the return from `confirm`. It records every start the page makes and counts the confirmations.
 */
async function serveHold(page, doc, { start, confirm, startStatus = 200 } = {}) {
  const seen = { starts: [], confirms: 0, provider: 0 };
  await page.route("**/console/v1/actions/*/hold", async (route) => {
    const ref = new URL(route.request().url()).pathname.split("/")[4];
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...doc, action_ref: ref }) });
  });
  await page.route("**/console/v1/actions/*/hold/start", async (route) => {
    seen.starts.push(JSON.parse(route.request().postData() ?? "null"));
    await route.fulfill({ status: startStatus, contentType: "application/json", body: JSON.stringify(start ?? (await startFixture("redirect_fresh"))) });
  });
  await page.route("https://idp.example.invalid/**", async (route) => {
    seen.provider += 1;
    // the provider's redirect back is to the console's own origin: a relative address would resolve against the provider's host and the browser would never return
    await route.fulfill({ status: 302, headers: { location: new URL("/actions?action=ready&kind=held.decide", page.url()).href }, body: "" });
  });
  await page.route("**/console/v1/actions/confirm", async (route) => {
    seen.confirms += 1;
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(confirm ?? (await answerFixture("recorded_refusal"))) });
  });
  return seen;
}

async function openOne(page, state = "waiting") {
  const s = await ctl(`/seed-approval?state=${state}`);
  await signInAs(page, "ops-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Actions" }).click();
  await page.getByRole("row").filter({ hasText: s.mask }).getByRole("button", { name: "Open action" }).click();
  const region = page.getByRole("region", { name: "One action" });
  await expect(region).toBeVisible();
  return region;
}

test("a held action that can be overridden shows its state in words, the reason, and Override and Refuse", async ({ page }) => {
  await serveHold(page, await fixture("overridable"));
  const region = await openOne(page);
  const held = region.getByRole("region", { name: "This action" });
  await expect(held.getByText("Not sent", { exact: true })).toBeVisible();
  await expect(held.getByText(/The balance read is older than the freshness limit/u)).toBeVisible();
  await expect(held.getByRole("button", { name: "Override" })).toBeEnabled();
  await expect(held.getByRole("button", { name: "Refuse" })).toBeEnabled();
  await expect(held.getByRole("button", { name: /Re-check now|Record outcome/u })).toHaveCount(0);
  const body = await page.content();
  for (const leak of ["NOT_SENT", "OVERRIDE", "hold_version", "hv_0123"]) expect(body).not.toContain(leak);
  await assertAccessible(page);
});

test("an override the backend says is not allowed is disabled and says why, and Refuse is still there", async ({ page }) => {
  await serveHold(page, await fixture("override_not_allowed"));
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  const override = held.getByRole("button", { name: "Override" });
  await expect(override).toBeDisabled();
  await expect(held.getByText("This action is prohibited, so an override is not available.")).toBeVisible();
  await expect(held.getByRole("button", { name: "Refuse" })).toBeEnabled();
  await assertAccessible(page);
});

test("a hold whose result is unknown offers Re-check now and Record outcome and no Override or Refuse anywhere", async ({ page }) => {
  await serveHold(page, await fixture("sent_result_unknown"));
  const held = (await openOne(page, "unknown")).getByRole("region", { name: "This action" });
  await expect(held.getByText("Sent, result not known", { exact: true })).toBeVisible();
  await expect(held.getByRole("button", { name: "Re-check now" })).toBeEnabled();
  await expect(held.getByRole("button", { name: "Record outcome" })).toBeEnabled();
  await expect(held.getByText("Do not send this action again until its result is known.")).toBeVisible();
  await expect(page.getByRole("button", { name: /Override|Refuse/u })).toHaveCount(0);
  await assertAccessible(page);
});

test("the popup shows the exact action, target, hold reason and evidence, and a reason is mandatory", async ({ page }) => {
  const seen = await serveHold(page, await fixture("overridable"));
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Override" }).click();
  const dialog = page.getByRole("dialog", { name: "Override" });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByText("To confirm that it is you, you will be asked to sign in again for this decision, then brought back here.")).toBeVisible();
  for (const text of ["Move a bounded amount between two of the enterprise's own accounts", "The balance read is older than the freshness limit, so Decurrent cannot act on it.", "Latest balance read", "Read taken", "Two minutes ago"]) {
    await expect(dialog.getByText(text, { exact: true })).toBeVisible();
  }
  // the fixture's target and its first evidence value are both the masked ••••1234, so the text is on the popup twice: once as the target and once as the evidence, each under its own label
  const termValue = (label) => dialog.locator("dt", { hasText: new RegExp(`^${label}$`, "u") }).locator("xpath=following-sibling::dd[1]");
  await expect(termValue("Target")).toHaveText("••••1234");
  await expect(termValue("Latest balance read")).toHaveText("••••1234");
  await expect(dialog.getByText("••••1234", { exact: true })).toHaveCount(2);
  await expect(dialog.getByLabel("Your reason")).toBeFocused();
  await assertAccessible(page);
  await dialog.getByRole("button", { name: "Override" }).click(); // no reason: the page does not send, and says why
  await expect(dialog.getByRole("alert")).toContainText("Say why");
  expect(seen.starts).toHaveLength(0);
  expect(seen.provider).toBe(0);
});

test("Escape closes the popup and gives the focus back, and Tab stays inside it", async ({ page }) => {
  await serveHold(page, await fixture("overridable"));
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  const opener = held.getByRole("button", { name: "Refuse" });
  await opener.click();
  const dialog = page.getByRole("dialog", { name: "Refuse" });
  await expect(dialog).toBeVisible();
  for (let i = 0; i < 6; i += 1) {
    await page.keyboard.press("Tab");
    expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  }
  for (let i = 0; i < 6; i += 1) {
    await page.keyboard.press("Shift+Tab");
    expect(await dialog.evaluate((d) => d.contains(document.activeElement))).toBe(true);
  }
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
  await expect(opener).toBeFocused();
});

test("a refusal starts one decision with the version shown and the person's reason, goes to the sign-in, and on the way back says what the backend said", async ({ page }) => {
  const doc = await fixture("overridable");
  const seen = await serveHold(page, doc);
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Refuse" }).click();
  const dialog = page.getByRole("dialog", { name: "Refuse" });
  await dialog.getByLabel("Your reason").fill("This transfer is not wanted.");
  await dialog.getByRole("button", { name: "Refuse" }).dblclick(); // a double click is one start
  const note = page.locator(".console-outcome");
  await expect(note).toContainText("Your refusal is recorded. Nothing was sent by this.");
  expect(seen.starts).toEqual([{ schema_version: "1.0", hold_version: doc.hold_version, decision: "REFUSE", reason: "This transfer is not wanted.", observed: null }]);
  expect(JSON.stringify(seen.starts)).not.toMatch(/allowed|tenant|token|usr_/iu);
  expect(seen.provider).toBe(1);
  expect(seen.confirms).toBe(1); // the return confirms once, and the address is cleaned so a reload does nothing twice
  expect(new URL(page.url()).search).toBe("");
  await expect(page.getByRole("dialog")).toHaveCount(0);
  await assertAccessible(page);
});

test("the provider says the sign-in was not strong enough: the page shows it as not done, in the backend's words", async ({ page }) => {
  await serveHold(page, await fixture("overridable"), { confirm: await answerFixture("refused_step_up") });
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Override" }).click();
  const dialog = page.getByRole("dialog", { name: "Override" });
  await dialog.getByLabel("Your reason").fill("Checked by hand.");
  await dialog.getByRole("button", { name: "Override" }).click();
  const note = page.locator(".console-outcome");
  await expect(note).toContainText("Not done.");
  await expect(note).toContainText("Your sign-in was not strong enough for this decision.");
  await expect(note).toHaveAttribute("role", "alert"); // the note is itself the alert (a locator inside it found none)
});

test("an override the backend refuses before any sign-in is shown in the backend's words, as not done, and the browser stays", async ({ page }) => {
  const seen = await serveHold(page, await fixture("overridable"), { start: await startFixture("refused_state_changed") });
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Override" }).click();
  const dialog = page.getByRole("dialog", { name: "Override" });
  await dialog.getByLabel("Your reason").fill("Checked by hand.");
  await dialog.getByRole("button", { name: "Override" }).click();
  await expect(dialog.getByRole("alert")).toContainText("The hold changed after you opened it, so the decision was not started. Open it again to see the current state.");
  expect(seen.provider).toBe(0);
  expect(seen.confirms).toBe(0);
  await expect(dialog.getByRole("button", { name: "Cancel" })).toBeVisible();
});

test("Record outcome asks what was seen and a reason, and sends both to the start; Re-check now asks for nothing and is a sign-in that does not ask for a fresh login", async ({ page }) => {
  const doc = await fixture("sent_result_unknown");
  const seen = await serveHold(page, doc, { confirm: await answerFixture("recorded_override") });
  const held = (await openOne(page, "unknown")).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Record outcome" }).click();
  const dialog = page.getByRole("dialog", { name: "Record outcome" });
  await dialog.getByRole("button", { name: "Record outcome" }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  expect(seen.starts).toHaveLength(0);
  await dialog.getByLabel("It happened").check();
  await dialog.getByLabel("Your reason").fill("The target's own statement shows the change.");
  await dialog.getByRole("button", { name: "Record outcome" }).click();
  await expect(page.locator(".console-outcome")).toBeVisible();
  expect(seen.starts[0]).toEqual({ schema_version: "1.0", hold_version: doc.hold_version, decision: "RECORD_OUTCOME", reason: "The target's own statement shows the change.", observed: "HAPPENED" });
});

test("Re-check now asks for no reason and says it will ask for a sign-in, not a fresh one", async ({ page }) => {
  const doc = await fixture("sent_result_unknown");
  const seen = await serveHold(page, doc, { start: await startFixture("redirect_recheck") });
  const held = (await openOne(page, "unknown")).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Re-check now" }).click();
  const again = page.getByRole("dialog", { name: "Re-check now" });
  await expect(again.getByLabel("Your reason")).toHaveCount(0);
  await expect(again.getByText("You will be asked to sign in, then brought back here. Re-checking changes nothing.")).toBeVisible();
  await again.getByRole("button", { name: "Re-check now" }).click();
  await expect(page.locator(".console-outcome")).toBeVisible();
  expect(seen.starts[0]).toEqual({ schema_version: "1.0", hold_version: doc.hold_version, decision: "RECHECK", reason: null, observed: null });
});

test("a start whose answer cannot be read says so, decided nothing, and the person may try again", async ({ page }) => {
  const seen = await serveHold(page, await fixture("overridable"), { startStatus: 503, start: {} });
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Refuse" }).click();
  const dialog = page.getByRole("dialog", { name: "Refuse" });
  await dialog.getByLabel("Your reason").fill("Not wanted.");
  await dialog.getByRole("button", { name: "Refuse" }).click();
  await expect(dialog.getByRole("alert")).toContainText("Nothing was decided. Try again.");
  await expect(dialog.getByRole("button", { name: "Refuse" })).toBeVisible();
  expect(seen.starts).toHaveLength(1);
  expect(seen.provider).toBe(0);
  expect(seen.confirms).toBe(0);
});

test("a return from the provider with nothing waiting says so and decides nothing", async ({ page }) => {
  const seen = await serveHold(page, await fixture("overridable"));
  await page.route("**/console/v1/actions/confirm", async (route) => { seen.confirms += 1; await route.fulfill({ status: 404, contentType: "application/json", body: "{}" }); });
  await signInAs(page, "ops-person");
  await page.goto("/actions?action=ready&kind=held.decide");
  await expect(page.locator(".console-outcome")).toContainText("There is no action waiting to be confirmed. Nothing was changed.");
  expect(seen.confirms).toBe(1);
});

test("each of the five states is drawn in its own plain words and none as a code", async ({ page }) => {
  const words = { NOT_COMMITTED: "Not committed yet", NOT_SENT: "Not sent", SENT_RESULT_UNKNOWN: "Sent, result not known", VERIFIED_HAPPENED: "Verified: it happened", VERIFIED_DID_NOT_HAPPEN: "Verified: it did not happen" };
  let current = await fixture("overridable");
  await page.route("**/console/v1/actions/*/hold", async (route) => {
    const ref = new URL(route.request().url()).pathname.split("/")[4];
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...current, action_ref: ref }) });
  });
  const s = await ctl("/seed-approval?state=waiting");
  await signInAs(page, "ops-person");
  const openAgain = async () => {
    await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Actions" }).click();
    await page.getByRole("row").filter({ hasText: s.mask }).getByRole("button", { name: "Open action" }).click();
  };
  for (const [state, word] of Object.entries(words)) {
    const doc = await fixture(state === "SENT_RESULT_UNKNOWN" ? "sent_result_unknown" : state.startsWith("VERIFIED") ? "verified_happened_no_controls" : state === "NOT_COMMITTED" ? "not_committed" : "overridable");
    current = { ...doc, execution_state: state };
    await page.reload();
    await openAgain();
    await expect(page.getByRole("region", { name: "One action" }).getByRole("region", { name: "This action" }).getByText(word, { exact: true })).toBeVisible();
    expect(await page.content()).not.toContain(state);
  }
});

test("words from the backend are drawn as text, never as markup", async ({ page }) => {
  const doc = await fixture("overridable");
  doc.hold_reason = `<img src=x onerror="window.__held_xss=1"> held`;
  await serveHold(page, doc);
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await expect(held.getByText(/<img src=x/u)).toBeVisible();
  expect(await page.evaluate(() => window.__held_xss)).toBeUndefined();
});
