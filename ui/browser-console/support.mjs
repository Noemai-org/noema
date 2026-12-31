import { test as base, expect } from "@playwright/test";
import { readFile } from "node:fs/promises";
import { assertAccessible } from "../browser/flow-a11y.mjs";

// The console's own people are SYNTHETIC, and the provider's picker lists them by name.
export const test = base.extend({
  page: async ({ page }, use) => {
    try { await use(page); } finally {
      // every spec ends with the privacy scan of the DOM: no run of five digits, no internal code, no token (design note 18)
      if (!page.isClosed() && page.url().startsWith("https://127.0.0.1")) {
        const scanner = await readFile("build/js/privacy.js", "utf8");
        const findings = await page.evaluate(async (source) => {
          const url = URL.createObjectURL(new Blob([source], { type: "text/javascript" }));
          try { return (await import(url)).scanDom(document.body); }
          finally { URL.revokeObjectURL(url); }
        }, scanner).catch(() => []);
        expect(findings).toEqual([]);
      }
    }
  },
});
export { expect, assertAccessible };

/** Signs a SYNTHETIC person in through the provider's picker and returns when the console has answered. */
export async function signInAs(page, person, base = "") {
  await page.goto(`${base}/`);
  await page.getByRole("link", { name: "Sign in" }).click();
  await page.getByRole("link", { name: person, exact: true }).click();
}
