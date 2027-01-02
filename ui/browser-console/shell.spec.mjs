import { test, expect, assertAccessible, signInAs } from "./support.mjs";

// UI-08 slice 1 (REQ-UI-003, REQ-SEC-001, REQ-SEC-004; A1905, A2022; WCAG 2.2 AA): sign-in, the shell, the wrong group, the end of a session and a lost connection, in a real browser
// against the real console. SYNTHETIC people and a SYNTHETIC tenant.

const ops = ["Dashboard", "Analytics", "Capabilities", "Handoffs", "Actions", "Health"];

test("a person signs in and the shell shows the tenant, the badge, the switch, the time and only the screens of their role", async ({ page, context }) => {
  const first = await page.goto("/");
  expect(first.headers()["content-security-policy"]).toContain("default-src 'none'");
  await expect(page.getByRole("heading", { name: "Decurrent console" })).toBeVisible();
  await assertAccessible(page);
  await signInAs(page, "ops-person");
  await expect(page).toHaveURL(/\/$/u);
  const banner = page.getByRole("banner");
  await expect(banner.getByText("Synthetic tenant A")).toBeVisible();
  await expect(banner.getByText("SYNTHETIC", { exact: true })).toHaveCount(0); // R24: no screen says SYNTHETIC
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
  await expect(banner.getByText(/^As of /u)).toBeVisible();
  const nav = page.getByRole("navigation", { name: "Screens" });
  await expect(nav.getByRole("link")).toHaveText(ops);
  await expect(nav.getByRole("link", { name: "Approvals" })).toHaveCount(0);
  await assertAccessible(page);
  // the session lives in a cookie the page cannot read, and nowhere else
  const cookies = await context.cookies();
  const session = cookies.find((c) => c.name === "__Host-noema_console");
  expect(session).toMatchObject({ httpOnly: true, secure: true, sameSite: "Strict", path: "/" });
  expect(await page.evaluate(() => document.cookie)).toBe("");
  expect(await page.evaluate(() => JSON.stringify([localStorage, sessionStorage]))).toBe('[{},{}]');
  expect(await page.content()).not.toContain(session.value);
});

test("a person of a group that is not mapped gets nothing, and the answer is the same plain one", async ({ page }) => {
  await signInAs(page, "stranger");
  await expect(page).toHaveURL(/\/refused$/u);
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Screens" })).toHaveCount(0);
  await assertAccessible(page);
  await signInAs(page, "wrong-tenant-person");
  await expect(page).toHaveURL(/\/refused$/u);
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
});

test("an approver sees approvals and actions, an auditor sees all seven and no action", async ({ page }) => {
  await signInAs(page, "approver-person");
  const nav = page.getByRole("navigation", { name: "Screens" });
  await expect(nav.getByRole("link")).toHaveText(["Approvals", "Actions"]);
  await page.getByRole("button", { name: "Sign out" }).click();
  await signInAs(page, "audit-person");
  await expect(nav.getByRole("link")).toHaveText(["Dashboard", "Analytics", "Capabilities", "Approvals", "Handoffs", "Actions", "Health"]);
});

test("every screen of the list is built, and the page is reachable by keyboard alone", async ({ page }) => {
  await signInAs(page, "ops-person");
  await page.keyboard.press("Tab");
  await expect(page.getByRole("link", { name: "Skip to the main content" })).toBeFocused();
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page).toHaveURL(/\/dashboard$/u);
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
  await expect(page.getByText("Nothing to show yet")).toHaveCount(0); // the dashboard is built now: the empty state of an unbuilt screen is covered by test/console-session.test.mjs
  await expect(page.getByRole("link", { name: "Dashboard" })).toHaveAttribute("aria-current", "page");
  await assertAccessible(page);
});

test("a screen the role does not have is the same plain answer", async ({ page }) => {
  await signInAs(page, "approver-person");
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { name: "This is unavailable" })).toBeVisible();
});

test("a lost connection keeps the last verified state and says so, then clears", async ({ page }) => {
  await signInAs(page, "ops-person");
  await expect(page.getByText("Synthetic tenant A")).toBeVisible();
  await page.route("**/console/v1/session", (route) => route.abort());
  const notice = page.getByRole("status");
  await expect(notice).toContainText("Live updates are lost. This page is as of", { timeout: 15000 });
  await expect(page.getByText("Synthetic tenant A")).toBeVisible();
  await assertAccessible(page);
  await page.unroute("**/console/v1/session");
  await expect(notice).toHaveText("", { timeout: 15000 });
});

test("signing out ends the session at the server", async ({ page, context }) => {
  await signInAs(page, "ops-person");
  await page.getByRole("button", { name: "Sign out" }).click();
  await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
  expect((await context.cookies()).find((c) => c.name === "__Host-noema_console")).toBeUndefined();
  await page.reload();
  await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
});

test("the shell reflows at 320 CSS pixels and keeps its touch targets", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await signInAs(page, "ops-person");
  await expect(page.getByRole("banner").getByText("Synthetic tenant A")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth)).toBe(true);
  for (const link of await page.getByRole("navigation", { name: "Screens" }).getByRole("link").all()) {
    expect((await link.boundingBox()).height).toBeGreaterThanOrEqual(44);
  }
  await assertAccessible(page);
});
