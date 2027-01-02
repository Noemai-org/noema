// The Principal's pages: the screen registry and the one copy file (design v3.2 sections 8, 11A, 11B; tests E34, E40, E41, E42, E46, E47, E49 and the confirmation-page rules of 8.4).
// SYNTHETIC fixtures are not used: these read ui/person/registry.json and ui/person/copy.en.json as they are.
import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

const read = (n) => JSON.parse(readFileSync(new URL(`../person/${n}`, import.meta.url), "utf8"));
const registry = () => read("registry.json");
const copy = () => read("copy.en.json");
const TARGETS = new Set(["home", "reload", "self", "requests", "request", "agents", "permissions", "activity", "settings", "confirm", "connect", "connect_submit", "narrow", "decline_offer", "receipt", "report"]);
const STATES = ["normal", "loading", "empty", "unavailable", "stale", "denied", "refused", "held", "long_running", "narrow"];
const BANNED = /\b(ticket|tickets|case|cases|complaint|complaints|investigation|investigations|resolution|queue|queues|customer|customers|unresolved)\b/i;

const keysOf = (reg) => {
  const out = new Set();
  for (const s of reg.screens) {
    out.add(s.name);
    for (const st of Object.values(s.states)) { for (const k of st.copy) out.add(k); out.add(st.action.label); }
  }
  for (const k of [reg.frame.title, reg.frame.brand, reg.frame.surface]) out.add(k);
  return out;
};

test("E47: every screen has a route, a permission, parts, copy keys and the full state set; every key it names exists in the copy file", () => {
  const reg = registry(), c = copy();
  assert.deepEqual(reg.state_set, STATES);
  const routes = new Set();
  for (const s of reg.screens) {
    assert.ok(s.route.startsWith("/me"), s.id);
    assert.ok(!routes.has(s.route), `duplicate route ${s.route}`);
    routes.add(s.route);
    assert.ok(s.permission && s.parts.length > 0, s.id);
    for (const st of STATES) assert.ok(s.states[st], `${s.id} has no ${st} state`);
  }
  for (const k of keysOf(reg)) assert.ok(k in c, `missing copy key ${k}`);
  for (const must of ["/me", "/me/requests", "/me/requests/:request_id", "/me/agents", "/me/permissions", "/me/activity", "/me/settings"]) assert.ok(routes.has(must), `no screen for ${must}`);
});

test("E47: no copy key is left over that no screen or the frame names", () => {
  const used = keysOf(registry());
  const frameKeys = new Set(Object.keys(copy()).filter((k) => k.startsWith("frame.") || k.startsWith("action.")));
  for (const k of Object.keys(copy())) assert.ok(used.has(k) || frameKeys.has(k), `orphan copy key ${k}`);
});

test("E34: every state of every screen has an action that goes somewhere, with a label; none is a dead end", () => {
  for (const s of registry().screens) {
    for (const [name, st] of Object.entries(s.states)) {
      assert.ok(st.action && TARGETS.has(st.action.to), `${s.id}/${name}: dead end or unknown target ${st.action && st.action.to}`);
      assert.ok(copy()[st.action.label], `${s.id}/${name}: the action has no label`);
    }
  }
});

test("E40, E41, E42, E49: the copy file has no synthetic label, no banned word, no five digits in a row, and never the name Noema", () => {
  for (const [k, v] of Object.entries(copy())) {
    assert.ok(!/synthetic|made-up/i.test(v), `${k}: a synthetic label`);
    assert.ok(!BANNED.test(v), `${k}: a banned word in "${v}"`);
    assert.ok(!/\d[\s,.\-]*\d[\s,.\-]*\d[\s,.\-]*\d[\s,.\-]*\d/.test(v), `${k}: five digits in a row`);
    assert.ok(!/noema/i.test(v) && !/noema/i.test(k), `${k}: the name Noema`);
  }
});

test("E49: the frame carries the Brand part and the name Decurrent, and every page title ends with it", () => {
  const reg = registry(), c = copy();
  assert.ok(reg.frame.parts.includes("Brand"));
  assert.equal(c[reg.frame.brand], "Decurrent");
  assert.match(c[reg.frame.title], /Decurrent/);
  for (const s of reg.screens) assert.ok(s.parts.includes("Brand"), `${s.id} does not use the Brand part`);
  assert.ok(reg.frame.parts.includes("SandboxMark"));
});

test("E46: re-skin. An alternate copy file with the same keys and other words resolves every key; the registry holds no sentence, colour or size of its own", () => {
  const alt = Object.fromEntries(Object.keys(copy()).map((k) => [k, `alt ${k}`]));
  for (const k of keysOf(registry())) assert.ok(k in alt, k);
  const text = JSON.stringify(registry());
  assert.ok(!/#[0-9a-fA-F]{3,8}\b/.test(text), "a raw colour in the registry");
  assert.ok(!/\b\d+(px|rem|em)\b/.test(text), "a raw size in the registry");
  for (const s of registry().screens) for (const st of Object.values(s.states)) for (const k of st.copy) assert.ok(/^[a-z_.]+$/.test(k), `${k} is a sentence, not a key`);
});

test("8.4: the confirmation page has the states the design names, in the order of what is true after a yes", () => {
  const rq = registry().screens.find((s) => s.id === "me.request");
  const names = Object.keys(rq.states);
  for (const n of ["pick_target", "none_of_these", "decline", "recorded", "committed", "sent", "checking", "done", "not_done", "expired", "void", "other_device", "held", "refused"]) assert.ok(names.includes(n), n);
  const order = ["recorded", "committed", "sent", "checking", "done", "not_done"].map((n) => names.indexOf(n));
  assert.deepEqual(order, [...order].sort((a, b) => a - b));
  const c = copy();
  assert.match(c["me.request.held.body"], /repeat/i, "a held action says whether to repeat");
  assert.match(c["me.request.checking.body"], /do not repeat/i);
  assert.ok(!/\b(rule|limit|threshold)\b/i.test(c["me.request.refused.body"]), "a refused action never shows a rule or a limit");
  assert.ok(!/(countdown|seconds left|hurry|expires in)/i.test(JSON.stringify(Object.entries(c).filter(([k]) => k.startsWith("me.request.")))), "no countdown");
  assert.ok(!/found|exists|does not exist|no such/i.test(c["me.request.denied.body"]), "the page never reveals whether someone else's record exists");
});

test("8.4: Confirm this action and Decline are two separate states, and neither is a default", () => {
  const rq = registry().screens.find((s) => s.id === "me.request");
  assert.equal(copy()["me.request.normal.action"], "Confirm this action");
  assert.ok(rq.states.decline);
  assert.notEqual(rq.states.normal.action.to, rq.states.decline.action.to);
});
