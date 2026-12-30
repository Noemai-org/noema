import { readFile } from "node:fs/promises";
import { test, expect, assertAccessible, signInAs } from "./support.mjs";

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017; INV-04, INV-07, INV-12, AGENT-13; WCAG 2.2 AA; the Steward's O9 of docs#485; A2381): the actions screen's held-action panel and its popup in a real
// browser, against the real console and its database for everything that exists (the sign-in, the actions list, the one action).
//
// WHAT IS INTERCEPTED, AND WHY. The core's hold route and the console's wiring of it are not built yet (status/UI-08.md, 30 Dec 2026), so the real console has no hold to serve. These specs answer the two hold
// routes of the browser (`GET` and `POST /console/v1/actions/{ref}/hold`) from the contracts' own fixtures with page.route, and read the body the page sent. Nothing else is faked. The contract fixtures are the
// answers the backend is bound to give, so what is tested is the page: what it draws for each state, what it offers, what it sends and what it never shows. When the core's route is wired the interception
// goes and the specs read the seed.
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
const answerFixture = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/console-held-result/${name}.json`, import.meta.url), "utf8"));
const ACTION = "inv_a1b2c3";

/** Answers the hold of whatever action is opened from the fixture `doc` (with that action's own reference), and records every POST the page makes. */
async function serveHold(page, doc, answer) {
  const posts = [];
  await page.route("**/console/v1/actions/*/hold", async (route) => {
    const ref = new URL(route.request().url()).pathname.split("/")[4];
    if (route.request().method() === "POST") {
      posts.push(JSON.parse(route.request().postData() ?? "null"));
      await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(answer ?? (await answerFixture("recorded"))) });
      return;
    }
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify({ ...doc, action_ref: ref }) });
  });
  return posts;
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
  const posts = await serveHold(page, await fixture("overridable"));
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Override" }).click();
  const dialog = page.getByRole("dialog", { name: "Override" });
  await expect(dialog).toBeVisible();
  for (const text of ["Move a bounded amount between two of the enterprise's own accounts", "The balance read is older than the freshness limit, so Noema cannot act on it.", "Latest balance read", "Read taken", "Two minutes ago"]) {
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
  expect(posts).toHaveLength(0);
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

test("a refusal sends one decision with the version shown and the person's reason, and says what the backend said", async ({ page }) => {
  const doc = await fixture("overridable");
  const posts = await serveHold(page, doc, { schema_version: "1.0", result: "RECORDED", code: null, text: "Your refusal is recorded. The action will not be sent." });
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Refuse" }).click();
  const dialog = page.getByRole("dialog", { name: "Refuse" });
  await dialog.getByLabel("Your reason").fill("This transfer is not wanted.");
  await dialog.getByRole("button", { name: "Refuse" }).dblclick(); // a double click is one decision
  await expect(dialog.getByRole("status")).toContainText("Your refusal is recorded. The action will not be sent.");
  expect(posts).toEqual([{ schema_version: "1.0", hold_version: doc.hold_version, decision: "REFUSE", reason: "This transfer is not wanted.", observed: null }]);
  expect(JSON.stringify(posts)).not.toMatch(/allowed|tenant|token|usr_/iu);
  await expect(dialog.getByRole("button", { name: "Refuse" })).toHaveCount(0); // once only: no second submit is offered
});

test("an override the backend refuses is shown in the backend's words, as not done", async ({ page }) => {
  await serveHold(page, await fixture("overridable"), await answerFixture("refused_state_changed"));
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Override" }).click();
  const dialog = page.getByRole("dialog", { name: "Override" });
  await dialog.getByLabel("Your reason").fill("Checked by hand.");
  await dialog.getByRole("button", { name: "Override" }).click();
  await expect(dialog.getByRole("alert")).toContainText("The state of the action changed after you opened it, so the override was not accepted.");
});

test("Record outcome asks what was seen and a reason, and sends both; Re-check now asks for nothing", async ({ page }) => {
  const doc = await fixture("sent_result_unknown");
  const posts = await serveHold(page, doc);
  const held = (await openOne(page, "unknown")).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Record outcome" }).click();
  const dialog = page.getByRole("dialog", { name: "Record outcome" });
  await dialog.getByRole("button", { name: "Record outcome" }).click();
  await expect(dialog.getByRole("alert")).toBeVisible();
  expect(posts).toHaveLength(0);
  await dialog.getByLabel("It happened").check();
  await dialog.getByLabel("Your reason").fill("The target's own statement shows the change.");
  await dialog.getByRole("button", { name: "Record outcome" }).click();
  await expect(dialog.getByRole("status")).toBeVisible();
  expect(posts[0]).toEqual({ schema_version: "1.0", hold_version: doc.hold_version, decision: "RECORD_OUTCOME", reason: "The target's own statement shows the change.", observed: "HAPPENED" });
  await dialog.getByRole("button", { name: "Close" }).click();
  await held.getByRole("button", { name: "Re-check now" }).click();
  const again = page.getByRole("dialog", { name: "Re-check now" });
  await expect(again.getByLabel("Your reason")).toHaveCount(0);
  await again.getByRole("button", { name: "Re-check now" }).click();
  await expect(again.getByRole("status")).toBeVisible();
  expect(posts[1]).toEqual({ schema_version: "1.0", hold_version: doc.hold_version, decision: "RECHECK", reason: null, observed: null });
});

test("a decision whose answer cannot be read says so and is not sent again", async ({ page }) => {
  await serveHold(page, await fixture("overridable"));
  let posts = 0;
  await page.route("**/console/v1/actions/*/hold", async (route) => {
    if (route.request().method() !== "POST") { await route.fallback(); return; }
    posts += 1;
    await route.fulfill({ status: 503, contentType: "application/json", body: "{}" });
  });
  const held = (await openOne(page)).getByRole("region", { name: "This action" });
  await held.getByRole("button", { name: "Refuse" }).click();
  const dialog = page.getByRole("dialog", { name: "Refuse" });
  await dialog.getByLabel("Your reason").fill("Not wanted.");
  await dialog.getByRole("button", { name: "Refuse" }).click();
  await expect(dialog.getByRole("alert")).toContainText("We could not confirm the result");
  await expect(dialog.getByRole("button", { name: "Refuse" })).toHaveCount(0);
  expect(posts).toBe(1);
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
