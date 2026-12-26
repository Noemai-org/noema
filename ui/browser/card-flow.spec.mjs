import { test as base, expect } from "@playwright/test";
import { build } from "esbuild";
import { createServer } from "node:http";
import { once } from "node:events";
import { networkInterfaces } from "node:os";
import { readFile } from "node:fs/promises";
import { scanVisibleText } from "../build/js/privacy.js";

// Local contract server, not the core. All events and credentials are synthetic.
const script = (await build({ stdin: { contents: `
  import { createElement } from 'react';
  import { createRoot } from 'react-dom/client';
  import { CardFlow } from './src/card-flow.ts';
  import { SlotCard } from './src/slot-card.ts';
  import { submitClarification, submitConfirmation, submitTextClarification } from './src/card-submit.ts';
  import { readEventStream } from './src/sse-reader.ts';
  const root = createRoot(document.getElementById('app'));
  window.presentV2 = async () => {
    const event = await (await fetch('/event/view')).json();
    root.render(createElement(CardFlow, { event, onText: (clarificationId, text, requestId) => submitTextClarification({ baseUrl: location.origin, sessionToken: 'synthetic-session', conversationRef: 'inv_SyntheticA', clarificationId, text, requestId }) }));
  };
  window.presentSlot = async () => {
    const card = await (await fetch('/slot')).json();
    root.render(createElement(SlotCard, { card, onAnswer: (clarificationId, text, requestId) => submitTextClarification({ baseUrl: location.origin, sessionToken: 'synthetic-session', conversationRef: 'inv_SyntheticA', clarificationId, text, requestId }) }));
  };
  window.present = async type => {
    const stream = await fetch('/event/' + type);
    await readEventStream(stream, event => {
      if (event.event !== 'clarification' && event.event !== 'confirmation') return;
      root.render(createElement(CardFlow, {
        event,
        onChoice: (_id, optionId, requestId) => submitClarification({ baseUrl: location.origin, sessionToken: 'synthetic-session', conversationRef: 'inv_SyntheticA', card: event.card, optionId, requestId }),
        onResponse: (_id, response) => submitConfirmation({ baseUrl: location.origin, sessionToken: 'synthetic-session', card: event.card, response })
      }));
    }, 65536);
  };
`, resolveDir: process.cwd(), loader: "js" }, bundle: true, format: "iife", platform: "browser", write: false, define: { "process.env.NODE_ENV": '"production"' } })).outputFiles[0].text;

const test = base.extend({ page: async ({ page }, use) => {
  try { await use(page); } finally {
    const fields = await page.evaluate(() => {
      const out = [document.body.textContent ?? ""];
      for (const el of [document.body, ...document.querySelectorAll("*")]) {
        for (const attr of el.attributes) out.push(attr.value);
        if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) out.push(el.value);
      }
      return out;
    });
    expect(fields.flatMap(scanVisibleText)).toEqual([]);
  }
} });

let server, origin, requests, closeFirst;
test.beforeAll(async () => {
  const address = Object.values(networkInterfaces()).flat().find(item => item?.internal && item.family === "IPv4")?.address;
  if (!address) throw new Error("Local test interface unavailable");
  const clarification = JSON.parse(await readFile("../contracts/fixtures/valid/sse-event/clarification.json", "utf8"));
  const confirmation = JSON.parse(await readFile("../contracts/fixtures/valid/sse-event/confirmation.json", "utf8"));
  const viewEvent = await readFile("../contracts/fixtures/valid/sse-event.v2/clarification_view.json");
  const slot = await readFile("../contracts/fixtures/valid/clarification-view/slot_text.json");
  const unavailable = await readFile("../contracts/fixtures/valid/errors.v3/dependency_unavailable_retryable.json");
  server = createServer(async (req, res) => {
    if (req.url === "/") return res.writeHead(200, { "content-type": "text/html" }).end('<!doctype html><div id="app"></div><script src="/bundle.js"></script>');
    if (req.url === "/event/view") return res.writeHead(200, { "content-type": "application/json" }).end(viewEvent);
    if (req.url === "/slot") return res.writeHead(200, { "content-type": "application/json" }).end(slot);
    if (req.url === "/bundle.js") return res.writeHead(200, { "content-type": "text/javascript" }).end(script);
    if (req.url === "/event/clarification" || req.url === "/event/confirmation") {
      const event = req.url.endsWith("clarification") ? clarification : confirmation;
      return res.writeHead(200, { "content-type": "text/event-stream" }).end(`event: ${event.event}\ndata: ${JSON.stringify(event)}\n\n`);
    }
    if (req.method !== "POST" || req.headers.authorization !== "Bearer synthetic-session") return res.writeHead(403).end();
    const chunks = []; for await (const chunk of req) chunks.push(chunk);
    requests.push({ path: req.url, body: JSON.parse(Buffer.concat(chunks).toString("utf8")) });
    if (req.url.includes("/messages")) {
      if (requests.length === 1 && closeFirst) { req.socket.destroy(); return; }
      if (requests.length === 1) return res.writeHead(503, { "content-type": "application/json" }).end(unavailable);
      return res.writeHead(202).end();
    }
    if (req.url.includes("/confirmations/")) return res.writeHead(409, { "content-type": "application/json" }).end(JSON.stringify({ error: { code: "CONFIRMATION_EXPIRED", message: "synthetic server detail", retryable: false, correlation_id: "corr_4c21f9" } }));
    return res.writeHead(404).end();
  });
  server.listen(0, address); await once(server, "listening");
  origin = `http://${address}:${server.address().port}`;
});
test.beforeEach(() => { requests = []; closeFirst = false; });
test.afterAll(async () => { server.closeAllConnections(); await new Promise(resolve => server.close(resolve)); });

test("A783: the core-shaped clarification is bound and retry retains its request ID", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.present("clarification"));
  await expect(page.getByText("Which transfer do you mean?")).toBeVisible();
  await page.getByRole("button", { name: "None of these" }).click();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[0].body).toEqual(requests[1].body);
  expect(requests[0].body.option_id).toBe("opt_none");
  expect(requests[0].body.clarification_id).toBe("clr_01J9X3A4B5");
  expect(requests[0].path).toBe("/v1/conversations/inv_SyntheticA/messages");
});

test("A783: a closed submission connection retries the same server-bound choice", async ({ page }) => {
  closeFirst = true;
  await page.goto(origin); await page.evaluate(() => window.present("clarification"));
  await page.getByRole("button", { name: "None of these" }).click();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[0].body).toEqual(requests[1].body);
});

test("A783: core-shaped confirmation submits its ID and shows fixed expired text", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.present("confirmation"));
  await page.getByRole("button", { name: "Accept" }).click();
  await expect(page.getByText("This has changed. Let me check again.")).toBeVisible();
  expect(requests).toHaveLength(1);
  expect(requests[0]).toEqual({ path: "/v1/confirmations/cfr_01J9X3C6D7", body: { request_id: "cfr_01J9X3C6D7", response: "ACCEPT" } });
  await expect(page.getByText("synthetic server detail")).toHaveCount(0);
});


test("A792: SLOT submits core ID and text, retrying the same request after a real 503", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.presentSlot());
  await expect(page.getByText("On which day, or at what time, did this happen?")).toBeVisible();
  await expect(page.getByText("fin.clarify.when")).toHaveCount(0);
  await page.getByLabel("Your answer").fill("Yesterday afternoon");
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[0].body).toEqual(requests[1].body);
  expect(requests[0].body.clarification_id).toBe("clr_01HZZZ2A");
  expect(requests[0].body.text).toBe("Yesterday afternoon");
  expect(requests[0].path).toBe("/v1/conversations/inv_SyntheticA/messages");
});

test("A792: SLOT retries the same text and request after the connection closes", async ({ page }) => {
  closeFirst = true;
  await page.goto(origin); await page.evaluate(() => window.presentSlot());
  await page.getByLabel("Your answer").fill("Yesterday afternoon");
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[0].body).toEqual(requests[1].body);
  expect(requests[0].body.text).toBe("Yesterday afternoon");
});

test("A792: an invalid SLOT answer stays editable and is never sent", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.presentSlot());
  await page.getByLabel("Your answer").fill("a".repeat(2001));
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText("Please check your answer.")).toBeVisible();
  expect(requests).toHaveLength(0);
  await page.getByLabel("Your answer").fill("Yesterday afternoon");
  await page.getByRole("button", { name: "Send" }).click();
  await expect.poll(() => requests.length).toBe(1);
  expect(requests[0].body.text).toBe("Yesterday afternoon");
});


test("A998: the unmounted v2 event routes its safe question to the text submitter", async ({ page }) => {
  await page.goto(origin); await page.evaluate(() => window.presentV2());
  await expect(page.getByText("On which day, or at what time, did this happen?")).toBeVisible();
  await page.getByLabel("Your answer").fill("Yesterday afternoon");
  await page.getByRole("button", { name: "Send" }).click();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect.poll(() => requests.length).toBe(2);
  expect(requests[0].body).toEqual(requests[1].body);
  expect(requests[0].body.clarification_id).toBe("clr_01HZZZ2A");
  expect(requests[0].body.text).toBe("Yesterday afternoon");
});
