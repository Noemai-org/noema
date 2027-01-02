import { test, expect, signInAs } from "./support.mjs";

// UI-08 slice 2 (A2021; INV-21): a sign-in for an action that is not finished in time is not accepted. The third console of the stack lets a begun action live one second; the spec makes
// the provider answer more slowly than that. SYNTHETIC. Nothing is changed: the emergency stop is still off afterwards.
const third = `https://127.0.0.1:${Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443") + 2}`;

test("a sign-in that comes back after the action expired is refused and nothing is changed", async ({ page }) => {
  await signInAs(page, "ops-person", third);
  const banner = page.getByRole("banner");
  // the provider answers slowly: the browser reaches its authorisation address after the action's life is over
  await page.route("**/authorize**", async (route) => { await new Promise((r) => setTimeout(r, 2500)); await route.continue(); });
  await banner.getByRole("button", { name: "Stop Decurrent" }).click();
  await banner.getByRole("button", { name: "Yes, stop Decurrent" }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Not done." })).toContainText("That sign-in was not accepted. Nothing was changed.", { timeout: 15000 });
  await expect(banner.getByText("Emergency stop: off")).toBeVisible();
});
