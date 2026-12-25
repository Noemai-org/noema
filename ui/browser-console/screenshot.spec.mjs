import { test, expect, signInAs } from "./support.mjs";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

// The screenshot sent to the Founder when a screen is usable (design note 13): the shell at a device scale factor of 2. SYNTHETIC. The folder is CONSOLE_SCREENSHOT_DIR, or test-results.
test.use({ deviceScaleFactor: 2, viewport: { width: 1280, height: 800 } });

test("the shell, signed in as an operator, is captured at 2x", async ({ page }) => {
  const dir = resolve(process.env.CONSOLE_SCREENSHOT_DIR ?? "test-results");
  mkdirSync(dir, { recursive: true });
  await signInAs(page, "ops-person");
  await page.getByRole("navigation", { name: "Screens" }).getByRole("link", { name: "Dashboard" }).click();
  await expect(page.getByRole("heading", { name: "Dashboard", level: 1 })).toBeVisible();
  await page.screenshot({ path: `${dir}/console-shell-ops-2x.png`, fullPage: true });
});
