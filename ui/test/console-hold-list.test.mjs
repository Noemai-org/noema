import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { createElement as h } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { parseHoldList, loadHoldList } from "../build/console/hold-list.js";
import { HoldListPanel } from "../build/console/hold-list-view.js";

// UI-08 (R20, R27 and R31 of 2 Jan 2027; REQ-UI-003; INV-12; AGENT-13): the page's view of console-hold-list.v1, the operator's one list of open holds. The hand written parser is held to the contract by its own
// fixtures. The page shows what the backend returned, a page at a time, in the backend's words, and asks for the next page with the cursor it was given: it never makes one, and it shows nothing for a role or a
// console the route answers 404 to. SYNTHETIC values.

const dir = (kind) => new URL(`../../contracts/fixtures/${kind}/console-hold-list/`, import.meta.url);
const fixtures = (kind) => readdirSync(dir(kind)).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir(kind)), "utf8"))]);

test("every valid console-hold-list fixture is read and every invalid one is no answer", () => {
  const ok = fixtures("valid");
  assert.ok(ok.length >= 3);
  for (const [f, doc] of ok) assert.notEqual(parseHoldList(doc), undefined, `valid/${f} must parse`);
  const bad = fixtures("invalid");
  assert.ok(bad.length >= 4);
  for (const [f, doc] of bad) assert.equal(parseHoldList(doc), undefined, `invalid/${f} must not parse`);
});

test("the panel draws each hold in words, with its state, its reason and a way to open the action, and the next page only when the backend gave a cursor", () => {
  const first = parseHoldList(JSON.parse(readFileSync(new URL("first_page.json", dir("valid")), "utf8")));
  const html = renderToStaticMarkup(h(HoldListPanel, { list: first, onOpen: () => {}, onMore: () => {} }));
  assert.match(html, /Open holds/u);
  assert.equal((html.match(/Open action/gu) ?? []).length, 2);
  assert.match(html, /Show more/u);
  assert.doesNotMatch(html, /hld_|inv_|SENT_RESULT_UNKNOWN|NOT_SENT/u, "no reference or internal code is shown");
  const last = parseHoldList(JSON.parse(readFileSync(new URL("last_page.json", dir("valid")), "utf8")));
  assert.doesNotMatch(renderToStaticMarkup(h(HoldListPanel, { list: last, onOpen: () => {}, onMore: () => {} })), /Show more/u);
  const empty = parseHoldList(JSON.parse(readFileSync(new URL("empty.json", dir("valid")), "utf8")));
  assert.match(renderToStaticMarkup(h(HoldListPanel, { list: empty, onOpen: () => {}, onMore: () => {} })), /No hold is open/u);
});

test("a 404 is no panel, a 401 is signed out, a bad body is a failure, and the cursor goes to the backend as given and never invented", async () => {
  const asked = [];
  const answer = (status, body) => async (url) => { asked.push(url); return { status, text: async () => JSON.stringify(body) }; };
  assert.deepEqual(await loadHoldList(answer(404, {}), null), { status: "gone" });
  assert.deepEqual(await loadHoldList(answer(401, {}), null), { status: "signedOut" });
  assert.deepEqual(await loadHoldList(answer(200, { nope: true }), null), { status: "failed" });
  const good = JSON.parse(readFileSync(new URL("first_page.json", dir("valid")), "utf8"));
  const r = await loadHoldList(answer(200, good), "abc.def_-1");
  assert.equal(r.status, "ok");
  assert.equal(asked.at(-1), "/console/v1/holds?cursor=abc.def_-1");
  assert.equal(asked[0], "/console/v1/holds");
  assert.deepEqual(await loadHoldList(answer(200, good), "not a cursor"), { status: "failed" }, "a cursor that is not one is never sent");
});
