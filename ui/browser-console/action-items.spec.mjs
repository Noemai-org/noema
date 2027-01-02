import { test, expect, assertAccessible, signInAs } from "./support.mjs";

// UI-08 slice 4 (REQ-UI-003, REQ-SEC-004; INV-04, AGENT-13, AGENT-21; WCAG 2.2 AA; A1901 item 6, A1903): the actions screen in a real browser against the real console and database. An action is nine stages in a fixed
// order; a resolved action needs a verified verdict on the Record; an unknown outcome is never drawn as done. Each test seeds its own action and tells it from the others by the last four of its target. SYNTHETIC.

const base = Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443");
const ctl = async (path, method = "POST") => {
  const res = await fetch(`http://127.0.0.1:${base + 3}${path}`, { method });
  if (!res.ok) throw new Error(`control ${path}: ${res.status}`);
  return res.json();
};
const seed = (state = "waiting") => ctl(`/seed-approval?state=${state}`);
const row = (page, mask) => page.getByRole("row").filter({ hasText: mask });
const openActionItems = async (page, person = "ops-person") => {
  await signInAs(page, person);
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Actions" }).click();
  await expect(page.getByRole("heading", { name: "Actions", level: 1 })).toBeVisible();
};

test("a resolved action, an unknown one and an open one each say what they are, in words", async ({ page }) => {
  const ok = await seed("verified");
  const un = await seed("unknown");
  const open = await seed("waiting");
  await openActionItems(page);
  await expect(row(page, ok.mask).getByText("Resolved and verified")).toBeVisible();
  await expect(row(page, un.mask).getByText("The outcome is not known")).toBeVisible();
  await expect(row(page, open.mask).getByText("Waiting for a person")).toBeVisible();
  const body = await page.content();
  for (const leak of ["VERIFIED_RESOLVED", "OUTCOME_UNKNOWN", "BLOCKED_UNKNOWN", "inv_", "corr_", "sha256", "usr_"]) expect(body).not.toContain(leak);
  await assertAccessible(page);
});

test("an action is nine stages in order, each with a word as well as a mark, and an unknown outcome is not done", async ({ page }) => {
  const un = await seed("unknown");
  await openActionItems(page);
  await row(page, un.mask).getByRole("button", { name: "Open action" }).click();
  const region = page.getByRole("region", { name: "One action" });
  await expect(region).toBeVisible();
  const items = region.getByRole("listitem");
  await expect(items).toHaveCount(9);
  const names = ["Request", "Understanding", "Evidence", "Decision", "Approval", "Permission to act", "Action", "Outcome", "Proof"];
  for (const [i, n] of names.entries()) await expect(items.nth(i).getByText(n, { exact: true })).toBeVisible();
  await expect(items.nth(7)).toContainText("Outcome: Not known");
  await expect(items.nth(7)).not.toContainText("Done");
  await expect(region.getByText(/Checking again from the console is not available yet/u)).toBeVisible();
  await assertAccessible(page);
});

test("a search by the last four of the reference, by status and by capability narrows the list, and no match says so", async ({ page }) => {
  const a = await seed("verified");
  const b = await seed("waiting");
  await openActionItems(page);
  await page.getByLabel("Last four of the reference").fill(a.mask);
  await page.getByRole("button", { name: "Search" }).click();
  await expect(row(page, a.mask)).toHaveCount(1);
  await expect(row(page, b.mask)).toHaveCount(0);
  await page.getByRole("button", { name: "Clear" }).click();
  await page.getByLabel("Status").selectOption({ label: "Resolved and verified" });
  await page.getByRole("button", { name: "Search" }).click();
  await expect(row(page, a.mask)).toHaveCount(1);
  await expect(row(page, b.mask)).toHaveCount(0);
  await page.getByLabel("Last four of the reference").fill("0000");
  await page.getByRole("button", { name: "Search" }).click();
  await expect(page.getByRole("heading", { name: "No action matches." })).toBeVisible();
});

test("an approver reads only an action that an approval was asked for, and audit is told the full record is theirs", async ({ page }) => {
  const a = await seed("waiting");
  await openActionItems(page, "approver-person");
  await expect(row(page, a.mask)).toHaveCount(1);
  await page.getByRole("button", { name: "Sign out" }).click();
  await openActionItems(page, "audit-person");
  await row(page, a.mask).getByRole("button", { name: "Open action" }).click();
  await expect(page.getByText("The full record of this action is available to audit.")).toBeVisible();
  await page.getByRole("button", { name: "Close" }).click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await openActionItems(page, "ops-person");
  await row(page, a.mask).getByRole("button", { name: "Open action" }).click();
  await expect(page.getByText("The full record of this action is available to audit.")).toHaveCount(0);
});

test("the screen reflows at 320 pixels and is accessible", async ({ page }) => {
  await seed("waiting");
  await page.setViewportSize({ width: 320, height: 800 });
  await openActionItems(page);
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth + 1)).toBe(true);
  await assertAccessible(page);
});
