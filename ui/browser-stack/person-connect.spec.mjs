// PGE-02 (REQ-PGE-003, REQ-PGE-004; design v3.4 8.3A to 8.3C, E5, E27): the Principal's connect journey in a real browser, against a running person origin. Opt-in, like the other stack checks:
// it runs only when NOEMA_PERSON_ORIGIN_URL names an origin that has a pushed request (NOEMA_PERSON_REQUEST_URI) for a synthetic agent (NOEMA_PERSON_CLIENT_ID), and is skipped otherwise. All data is SYNTHETIC.
import { test, expect } from "@playwright/test";

const origin = process.env.NOEMA_PERSON_ORIGIN_URL;
const requestUri = process.env.NOEMA_PERSON_REQUEST_URI;
const clientId = process.env.NOEMA_PERSON_CLIENT_ID;
test.skip(!origin || !requestUri || !clientId, "no person origin is running for this check");

const start = () => `${origin}/connect/start?client_id=${encodeURIComponent(clientId)}&request=${encodeURIComponent(requestUri)}`;
const banned = /\b(noema|synthetic|ticket|complaint|investigation|resolution|queue|customer|unresolved)\b/i;

test("the consent page switches nothing on, shows no banned word, and the yes goes back to the agent", async ({ page }) => {
  await page.goto(start());
  await expect(page.locator("header")).toHaveText(/\S/);
  await expect(page.getByText("Nothing is switched on.")).toBeVisible();
  for (const box of await page.locator("input[type=checkbox]").all()) await expect(box).not.toBeChecked();
  expect(await page.locator("body").innerText()).not.toMatch(banned);
  expect(await page.locator("body").innerText()).not.toMatch(/[0-9]{5}/);
  await page.locator("input[type=checkbox]").first().check();
  await Promise.all([page.waitForURL(/\/connect\/consent$/), page.getByRole("button", { name: /connect/i }).click()]);
  const back = page.getByRole("link", { name: "Return to the agent" });
  await expect(back).toBeVisible();
  expect(await page.locator("body").innerText()).not.toMatch(/code=|state=|iss=/);
});

test("the consent page does not render inside a frame", async ({ page }) => {
  await page.setContent(`<iframe id="f" src="${start()}"></iframe>`);
  const frame = page.frameLocator("#f");
  await expect(frame.getByRole("button")).toHaveCount(0);
  await expect(frame.locator("input[type=checkbox]")).toHaveCount(0);
});

test("a second use of the same consent connects nothing", async ({ page }) => {
  await page.goto(start());
  const token = await page.locator("input[name=token]").inputValue();
  await page.locator("input[type=checkbox]").first().check();
  await page.getByRole("button", { name: /connect/i }).click();
  const again = await page.request.post(`${origin}/connect/consent`, { form: { token, decision: "connect", look: "x" }, headers: { Origin: origin } });
  expect(await again.text()).not.toContain("Return to the agent");
});
