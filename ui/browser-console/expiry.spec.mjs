import { test, expect, signInAs } from "./support.mjs";

// UI-08 slice 1 (REQ-SEC-001; A2028): a session ends by silence. The second console of the harness has a short idle length (SYNTHETIC); the open page polls, and a poll is not use.
const second = `https://127.0.0.1:${Number(process.env.NOEMA_CONSOLE_BROWSER_STACK_PORT ?? "18443") + 1}`;

test("an unattended page ends at the idle length and says the session has ended", async ({ page }) => {
  await signInAs(page, "ops-person", second);
  await expect(page.getByRole("banner").getByText("Synthetic tenant A")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Your session has ended" })).toBeVisible({ timeout: 20000 });
  await expect(page.getByRole("link", { name: "Sign in" })).toBeVisible();
  await expect(page.getByRole("navigation", { name: "Screens" })).toHaveCount(0);
});
