import { test as base, expect } from "@playwright/test";
import { build } from "esbuild";
import { createServer } from "node:http";
import { once } from "node:events";
import { readFile } from "node:fs/promises";
import { scanVisibleText } from "../build/js/privacy.js";
import { assertAccessible } from "./flow-a11y.mjs";
// Local contract server, not the core. All credentials and data are synthetic.
const bundle = (await build({ stdin: { contents: `
  import { createElement } from 'react'; import { createRoot } from 'react-dom/client';
  import { ApprovalPacketPanel } from './src/approval-packet-panel.ts';
  const root = createRoot(document.getElementById('app'));
  window.present = confirmationId => root.render(createElement(ApprovalPacketPanel, {baseUrl: location.origin, sessionToken: 'synthetic-session', confirmationId}));
`, resolveDir: process.cwd(), loader: "js" }, bundle: true, format: "iife", platform: "browser", write: false, define: { "process.env.NODE_ENV": '"production"' } })).outputFiles[0].text;
const test = base.extend({ page: async ({ page }, use) => { try { await use(page); } finally {
  const fields = await page.evaluate(() => { const out = [document.body.textContent ?? ""]; for (const el of [document.body, ...document.querySelectorAll("*")]) { for (const a of el.attributes) out.push(a.value); if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) out.push(el.value); } return out; });
  expect(fields.flatMap(scanVisibleText)).toEqual([]); await assertAccessible(page);
} } });
let server, origin, mode;
test.beforeAll(async () => {
  const fixture = await readFile("../contracts/fixtures/valid/approval-packet-view/full_with_delegation.json", "utf8");
  server = createServer((req, res) => {
    if (req.url === "/") return res.writeHead(200, {"content-type":"text/html"}).end('<!doctype html><html lang="en"><head><title>Approval</title></head><body><main id="app"></main><script src="/bundle.js"></script></body></html>');
    if (req.url === "/bundle.js") return res.writeHead(200, {"content-type":"text/javascript"}).end(bundle);
    if (req.url === "/v1/confirmations/cfr_2Q8/packet" && req.headers.authorization === "Bearer synthetic-session") {
      if (mode === "drop") return req.socket.destroy();
      if (mode === "error") return res.writeHead(503, {"content-type":"application/json"}).end('{"error":{"code":"DEPENDENCY_UNAVAILABLE"}}');
      return res.writeHead(200, {"content-type":"application/json"}).end(fixture);
    }
    return res.writeHead(404).end();
  });
  server.listen(0, "127.0.0.1"); await once(server, "listening"); origin = `http://127.0.0.1:${server.address().port}`;
});
test.beforeEach(() => { mode = "ok"; });
test.afterAll(async () => { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); });
test("A900: authenticated projected packet loads and decisions stay disabled", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.present("cfr_2Q8"));
  await expect(page.getByText("The charge differs from the refund")).toBeVisible();
  await expect(page.getByRole("button", {name:"Approve"})).toBeDisabled();
});
for (const fault of ["drop", "error"]) test(`A900: ${fault} shows fixed unavailable text`, async ({ page }) => {
  mode = fault; await page.goto(origin); await page.evaluate(() => window.present("cfr_2Q8"));
  await expect(page.getByRole("status")).toHaveText("Approval details are unavailable.");
});

test("A900: switching the confirmation never keeps the previous packet visible", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.present("cfr_2Q8"));
  await expect(page.getByText("The charge differs from the refund")).toBeVisible();
  await page.evaluate(() => window.present("cfr_3Q9"));
  await expect(page.getByText("The charge differs from the refund")).toHaveCount(0);
  await expect(page.getByRole("status")).toHaveText("Approval details are unavailable.");
});
