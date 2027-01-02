import { test, expect, assertAccessible, signInAs } from "./support.mjs";

// UI-08 slice 4 (REQ-UI-003, REQ-TRU-009, REQ-SEC-001, REQ-SEC-004; INV-12, INV-25, AGENT-13, AGENT-21; WCAG 2.2 AA; A1901 item 4, A1905): the approvals screen in a real browser against the real console, the
// real database and the SYNTHETIC identity provider. The core's confirmation route is a STAND-IN of the harness (console/app/approvals_seed_test.go): it records what it was sent and, when it accepts,
// writes the answer row, so the page can show what follows. Each test seeds its own request through the control port and tells it from the others by the last four of its target. SYNTHETIC data.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const seed = (state = "waiting") => ctl(`/seed-approval?state=${state}`);
const calls = () => ctl("/core-calls", "GET");
const row = (page, mask) => page.getByRole("row").filter({ hasText: mask });
const openApprovals = async (page, person = "approver-person") => {
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Approvals" }).click();
  await expect(page.getByRole("heading", { name: "Approvals", level: 1 })).toBeVisible();
};
const pick = (page, person) => page.getByRole("link", { name: person, exact: true }).click();

test.afterEach(async () => { await ctl("/core-mode?mode=accept"); await ctl("/issue?kind=normal"); });

test("a waiting approval shows the exact action, its masked target, the amount in words and when it expires", async ({ page }) => {
  const { mask } = await seed();
  await openApprovals(page);
  const r = row(page, mask);
  await expect(r).toHaveCount(1);
  await expect(r.getByText("Waiting for your decision")).toBeVisible();
  await expect(r.getByText(`item ending ${mask}`)).toBeVisible();
  await expect(r.getByText("NGN 2 million minor units")).toBeVisible();
  await expect(r.getByText(/UTC$/u)).toBeVisible();
  const body = await page.content();
  for (const leak of ["AWAITING_DECISION", "cfr_", "inv_", "sha256", "syn.cap.correction", "usr_"]) expect(body).not.toContain(leak);
  await assertAccessible(page);
});

test("Review shows the request with the pack's own labels and no code or hash, and the answer buttons wait for a confirmation", async ({ page }) => {
  const { mask } = await seed();
  await openApprovals(page);
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  const panel = page.getByRole("region", { name: "What you are asked to approve" });
  for (const text of ["Correct an item", "The amounts differ", "Reserved", "Verified connector", "New payee", "High amount", "An automated agent asked for this"]) await expect(panel.getByText(text).first()).toBeVisible();
  await expect(panel.getByText("Plus: Amount recorded by the enterprise, NGN 2 million 500 thousand minor units")).toBeVisible();
  await expect(panel.getByText("Minus: Amount the person was charged, NGN 500 thousand minor units")).toBeVisible();
  for (const leak of ["RESERVED", "new_payee", "evs_", "dec_9F1", "sha256"]) expect(await page.content()).not.toContain(leak);
  await panel.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByRole("group", { name: "Approve" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Yes, approve" })).toBeFocused();
  await page.getByRole("button", { name: "Cancel" }).click();
  expect((await calls()).filter((c) => c.Request).length).toBe(0);
  await assertAccessible(page);
});

test("a decline is signed in again for, sent once to the core with the approval token the identity provider signed for the packet, and no identity, and the page says it was recorded", async ({ page }) => {
  const { mask, request } = await seed();
  const before = (await calls()).length;
  await openApprovals(page);
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  await page.getByRole("button", { name: "Decline" }).click();
  await page.getByRole("button", { name: "Yes, decline" }).click();
  await pick(page, "approver-person");
  await expect(page.getByRole("status").filter({ hasText: "Your answer was recorded. Decurrent checks again before anything is sent." })).toBeVisible();
  const sent = (await calls()).slice(before);
  expect(sent).toEqual([{ Request: request, Response: "DECLINE", Bearer: true, Evidence: true, Audience: "approver" }]);
  await page.getByRole("button", { name: "All approvals" }).click();
  await expect(row(page, mask).getByText("Declined")).toBeVisible();
  expect(await page.content()).not.toMatch(/eyJ[A-Za-z0-9_-]{10,}/u); // no token in the page
});

test("an approval shows the real state after it: checking again, and never a verified it was not", async ({ page }) => {
  const { mask, request } = await seed();
  const before = (await calls()).length;
  await openApprovals(page);
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  await page.getByRole("button", { name: "Approve" }).click();
  await page.getByRole("button", { name: "Yes, approve" }).click();
  await pick(page, "approver-person");
  await expect(page.getByRole("status").filter({ hasText: "Your answer was recorded" })).toBeVisible();
  expect((await calls()).slice(before)).toEqual([{ Request: request, Response: "ACCEPT", Bearer: true, Evidence: true, Audience: "approver" }]);
  await page.getByRole("button", { name: "All approvals" }).click();
  await expect(row(page, mask).getByText("Approved: Decurrent is checking again")).toBeVisible();
  await expect(row(page, mask).getByText(/verified/u)).toHaveCount(0);
  await expect(row(page, mask).getByRole("button", { name: "Review and answer" })).toHaveCount(0);
});

test("a verified approval says done and verified, and an expired or answered one has no answer button", async ({ page }) => {
  const v = await seed("verified");
  const e = await seed("expired");
  await openApprovals(page);
  await page.getByRole("button", { name: "All approvals" }).click();
  await expect(row(page, v.mask).getByText("Approved: done and verified")).toBeVisible();
  await expect(row(page, e.mask).getByText("Expired before anyone answered")).toBeVisible();
  for (const m of [v.mask, e.mask]) {
    await expect(row(page, m).getByRole("button", { name: "Review and answer" })).toHaveCount(0);
    await expect(row(page, m).getByRole("button", { name: "Review" })).toBeVisible();
  }
});

test("a core that refuses the answer is told in plain words and nothing is said to be recorded", async ({ page }) => {
  const { mask } = await seed();
  await ctl("/core-mode?mode=expired");
  await openApprovals(page);
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  await page.getByRole("button", { name: "Decline" }).click();
  await page.getByRole("button", { name: "Yes, decline" }).click();
  await pick(page, "approver-person");
  await expect(page.getByRole("alert").filter({ hasText: "This request expired before it was answered. Nothing was changed." })).toBeVisible();
  await expect(page.getByText("Your answer was recorded")).toHaveCount(0);
  await ctl("/core-mode?mode=down");
  await page.goto("/approvals");
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  await page.getByRole("button", { name: "Decline" }).click();
  await page.getByRole("button", { name: "Yes, decline" }).click();
  await pick(page, "approver-person");
  await expect(page.getByRole("alert").filter({ hasText: "We could not confirm the result" })).toBeVisible();
});

test("an operator has no approvals screen, and the audit role reads the list but cannot answer", async ({ page }) => {
  const { mask } = await seed();
  await signInAs(page, "ops-person");
  await expect(page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Approvals" })).toHaveCount(0);
  await page.goto("/approvals");
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
  await page.getByRole("button", { name: "Sign out" }).click();
  await openApprovals(page, "audit-person");
  await expect(row(page, mask)).toHaveCount(1);
  await expect(page.getByText("Your role can read this list. Only an approver can answer.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Review and answer" })).toHaveCount(0);
});

test("when live updates are lost the page keeps the last verified list and says so", async ({ page }) => {
  const { mask } = await seed();
  await openApprovals(page);
  await expect(row(page, mask)).toHaveCount(1);
  await page.route("**/console/v1/approvals?*", (route) => route.abort());
  await expect(page.getByRole("status").filter({ hasText: "Live updates are lost" })).toBeVisible({ timeout: 15000 });
  await expect(row(page, mask)).toHaveCount(1);
});

test("the screen reflows at 320 pixels and is accessible with the request open", async ({ page }) => {
  const { mask } = await seed();
  await page.setViewportSize({ width: 320, height: 800 });
  await openApprovals(page);
  await row(page, mask).getByRole("button", { name: "Review and answer" }).click();
  await expect(page.getByRole("region", { name: "What you are asked to approve" })).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1)).toBe(true);
  await assertAccessible(page);
});
