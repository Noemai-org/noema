import test from "node:test";
import assert from "node:assert/strict";
import { parseSession, screenLabel, roleLabel, SCREEN_ORDER, emptyState } from "../build/console/session.js";

// UI-08 slice 1 (REQ-UI-003, AGENT-13; design note 2): the page shows only what the backend verified, in plain words. parseSession is closed: a response that is not exactly console-session.v1
// is no session. SYNTHETIC values.

const good = () => ({
  schema_version: "1.0", tenant: { name: "Synthetic tenant A", synthetic: true }, signed_in_as: "You", role: "ops",
  screens: ["dashboard", "cases"], actions: ["brake.engage"], as_of: "2026-12-24T09:00:00Z",
  kill_switch: { on: false, since: null, scoped_brakes: 0 }, live: { heartbeat_interval_seconds: 15, refresh_interval_seconds: 10 }, session_expires_at: "2026-12-24T10:00:00Z",
});

test("a response that is console-session.v1 is a session", () => {
  const s = parseSession(good());
  assert.equal(s?.tenant.name, "Synthetic tenant A");
  assert.equal(s?.tenant.synthetic, true);
  assert.deepEqual(s?.screens, ["dashboard", "cases"]);
  assert.equal(s?.killSwitch.on, false);
  assert.equal(s?.refreshSeconds, 10);
});

test("anything else is no session", () => {
  const bad = [
    null, undefined, "x", 7, [], {},
    { ...good(), extra: 1 },
    { ...good(), schema_version: "2.0" },
    { ...good(), role: "admin" },
    { ...good(), screens: [] },
    { ...good(), screens: ["dashboard", "dashboard"] },
    { ...good(), screens: ["billing"] },
    { ...good(), actions: ["mode.change", "nope"] },
    { ...good(), tenant: { name: "", synthetic: true } },
    { ...good(), tenant: { name: "Tenant 12345", synthetic: true } },
    { ...good(), tenant: { name: "A", synthetic: "yes" } },
    { ...good(), as_of: "yesterday" },
    { ...good(), kill_switch: { on: "no", since: null, scoped_brakes: 0 } },
    { ...good(), kill_switch: { on: true, since: "soon", scoped_brakes: 0 } },
    { ...good(), kill_switch: { on: false, since: null, scoped_brakes: -1 } },
    { ...good(), live: { heartbeat_interval_seconds: 0, refresh_interval_seconds: 10 } },
    { ...good(), live: { heartbeat_interval_seconds: 15 } },
  ];
  for (const b of bad) assert.equal(parseSession(b), undefined, JSON.stringify(b));
});

test("every screen and role has a plain label, and the order is the design's", () => {
  assert.deepEqual(SCREEN_ORDER, ["dashboard", "analytics", "capabilities", "approvals", "handoffs", "cases", "health"]);
  for (const s of SCREEN_ORDER) assert.match(screenLabel(s), /^[A-Z][a-z]+( [a-z]+)*$/u);
  assert.equal(roleLabel("ops"), "Operations");
  assert.equal(roleLabel("approver"), "Approver");
  assert.equal(roleLabel("audit"), "Audit");
});

test("an empty state says honestly that nothing is built yet and shows no number", () => {
  for (const s of SCREEN_ORDER) {
    const e = emptyState(s);
    assert.match(e.title, /^Nothing to show yet$/u);
    assert.match(e.body, /not available in this release/u);
    assert.doesNotMatch(e.body, /[0-9]/u, "an empty state invents no figure");
    assert.doesNotMatch(e.body, /[a-z]+\.[a-z]+/u, "no internal code");
  }
});
