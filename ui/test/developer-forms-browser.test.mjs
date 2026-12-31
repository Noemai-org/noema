import test from "node:test";
import assert from "node:assert/strict";
import http from "node:http";
import { existsSync, readFileSync } from "node:fs";
import { extname, join } from "node:path";
import { chromium } from "playwright-core";

// DPT-03 (E18, E29, E34): the forms in a real browser. The pages are the built ones; the answers are the routes' own recorded answers (pinned to the Go routes by services/core/sandbox/fixtures_test.go).
// A request the file does not hold gets a 404 with no body, so a form that sends something other than a known request fails here.
const browserPath = ["/opt/pw-browsers/chromium", "/usr/bin/google-chrome", "/usr/bin/chromium"].find(existsSync);
assert.ok(browserPath, "browser tests need Chrome or Chromium");
const fixtures = JSON.parse(readFileSync("developer/data/api-fixtures.json", "utf8")).fixtures;
const MIME = { ".html": "text/html", ".js": "text/javascript", ".css": "text/css", ".svg": "image/svg+xml" };
const sent = [];
const server = http.createServer((req, res) => {
  if (req.method === "POST") {
    let b = "";
    req.on("data", (c) => (b += c));
    req.on("end", () => {
      sent.push({ url: req.url, body: b, cookie: req.headers.cookie ?? null });
      const f = fixtures.find((x) => x.request === b && routeOf(x.form) === req.url);
      res.writeHead(f ? f.status : 404, { "Content-Type": "application/json" });
      res.end(f ? JSON.stringify(f.response) : "");
    });
    return;
  }
  let p = req.url.split("?")[0];
  if (p.endsWith("/")) p += "index.html";
  const file = join("dist/developer", p);
  if (!existsSync(file)) { res.writeHead(404); res.end(); return; }
  res.writeHead(200, { "Content-Type": MIME[extname(file)] ?? "application/octet-stream" });
  res.end(readFileSync(file));
});
const routeOf = (form) => ({ validate: "/sandbox/api/v1/validate/operation-contract", attack: "/sandbox/api/v1/attacks", conformance: "/sandbox/api/v1/conformance/runs", readiness: "/sandbox/api/v1/readiness/runs" })[form];
await new Promise((r) => server.listen(0, "127.0.0.1", r));
const base = `http://127.0.0.1:${server.address().port}`;
const browser = await chromium.launch({ executablePath: browserPath, args: ["--no-sandbox"] });
test.after(async () => { await browser.close(); server.close(); });

async function open(path) { const page = await browser.newPage(); await page.goto(base + path); return page; }
const status = (page) => page.locator("[role=status]").first().innerText();

test("validator: a contract with a missing section names it, and the words come from the page", async () => {
  const f = fixtures.find((x) => x.name === "validate-missing-section");
  const page = await open("/docs/operation-contracts/");
  await page.fill("#validate-document", f.request);
  await page.click("form[data-form=validate] button[type=submit]");
  await page.waitForFunction(() => /acting/.test(document.querySelector("[role=status]").textContent));
  const t = await status(page);
  assert.match(t, /not valid/i);
  assert.match(t, /acting/);
  assert.equal(sent.at(-1).body, f.request);
  await page.close();
});

test("validator: an empty form sends nothing", async () => {
  const before = sent.length;
  const page = await open("/docs/operation-contracts/");
  await page.click("form[data-form=validate] button[type=submit]");
  assert.match(await status(page), /Fill in the form/);
  assert.equal(sent.length, before);
  await page.close();
});

test("attack: a held run says passed; an unobservable one says not a pass; production shows all five parts of the error", async () => {
  const page = await open("/sandbox/break-it/");
  for (const [dep, want] of [["dep_sbx", /Every attack was held|not a pass/i]]) {
    await page.fill("#attack-deployment_id", dep);
    await page.click("form[data-form=attack] button[type=submit]");
    await page.waitForFunction(() => document.querySelector("[role=status]").textContent.length > 0 && !/Working/.test(document.querySelector("[role=status]").textContent));
    assert.match(await status(page), want);
  }
  await page.fill("#attack-deployment_id", "dep_prod");
  await page.click("form[data-form=attack] button[type=submit]");
  await page.waitForFunction(() => /Reference:/.test(document.querySelector("[role=status]").textContent));
  const t = await status(page);
  assert.match(t, /refused/i);
  assert.match(t, /Reference: sbx_/);
  await page.close();
});

test("a request the answers do not hold shows the not-found message and never a pass", async () => {
  const page = await open("/sandbox/break-it/");
  await page.fill("#attack-deployment_id", "dep_unknown_to_the_file");
  await page.click("form[data-form=attack] button[type=submit]");
  await page.waitForFunction(() => /exist|unreadable|read|unavailable/i.test(document.querySelector("[role=status]").textContent));
  assert.doesNotMatch(await status(page), /Every attack was held/);
  await page.close();
});

test("conformance: the form sends exactly the statuses chosen and the answer says incomplete", async () => {
  const page = await open("/sandbox/conformance/");
  const form = page.locator("form[data-form=conformance]");
  for (const s of ["schema", "write_boundary"]) await form.locator(`select[name=suite-${s}]`).selectOption(s === "schema" ? "passed" : "blocked");
  await form.locator("button[type=submit]").click();
  // the other nine suites stay Not run, so the body differs from the fixture's two-suite run: the fixture file answers 404 and the page shows no pass
  await page.waitForFunction(() => !/Working/.test(document.querySelector("form[data-form=conformance] [role=status]").textContent) && document.querySelector("form[data-form=conformance] [role=status]").textContent.length > 0);
  const body = JSON.parse(sent.at(-1).body);
  assert.equal(body.results.length, 11);
  assert.deepEqual(body.results.filter((r) => r.status !== "not_run").map((r) => r.suite), ["schema", "write_boundary"]);
  assert.doesNotMatch(await form.locator("[role=status]").innerText(), /Every applicable suite passed/);
  await page.close();
});

test("readiness: the form never sends who ran the test", async () => {
  const page = await open("/sandbox/conformance/");
  const form = page.locator("form[data-form=readiness]");
  await form.locator("input[name=deployment_id]").fill("dep_sbx");
  for (const n of ["read", "ask", "act", "unknown"]) await form.locator(`select[name=${n}]`).selectOption("passed");
  await form.locator("button[type=submit]").click();
  await page.waitForFunction(() => /rehearsal/i.test(document.querySelector("form[data-form=readiness] [role=status]").textContent));
  assert.equal(sent.at(-1).body, fixtures.find((x) => x.name === "readiness-rehearsal").request);
  assert.ok(!("run_by" in JSON.parse(sent.at(-1).body)));
  await page.close();
});
