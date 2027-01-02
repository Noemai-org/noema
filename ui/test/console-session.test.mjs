import test from "node:test";
import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";
import { parseSession, screenLabel, roleLabel, SCREEN_ORDER, emptyState } from "../build/console/session.js";

// UI-08 slice 1 (REQ-UI-003, AGENT-13; design note 2): the page shows only what the backend verified, in plain words. parseSession is closed: a response that is not exactly console-session.v1
// is no session. SYNTHETIC values.

const good = () => ({
  schema_version: "1.0", tenant: { name: "Synthetic tenant A", synthetic: true }, signed_in_as: "You", role: "ops",
  screens: ["dashboard", "actions"], actions: ["brake.engage"], as_of: "2026-12-24T09:00:00Z",
  kill_switch: { on: false, since: null, scoped_brakes: 0 }, handoffs_waiting: 3, live: { heartbeat_interval_seconds: 15, refresh_interval_seconds: 10 }, session_expires_at: "2026-12-24T10:00:00Z",
});

test("a response that is console-session.v1 is a session", () => {
  const s = parseSession(good());
  assert.equal(s?.tenant.name, "Synthetic tenant A");
  assert.equal(s?.tenant.synthetic, true);
  assert.deepEqual(s?.screens, ["dashboard", "actions"]);
  assert.equal(s?.killSwitch.on, false);
  assert.equal(s?.refreshSeconds, 10);
  assert.equal(s?.handoffsWaiting, 3);
});

// UI-08 slice 3 (A2050): the number waiting is a whole number, or null (not available); it is never a string, a negative or a fraction, and it is a required member.
test("the number waiting is a count or null and nothing else", () => {
  assert.equal(parseSession({ ...good(), handoffs_waiting: null })?.handoffsWaiting, null);
  assert.equal(parseSession({ ...good(), handoffs_waiting: 0 })?.handoffsWaiting, 0);
  for (const bad of [-1, 1.5, "3", true, undefined, [], {}, 9007199254740992]) {
    assert.equal(parseSession({ ...good(), handoffs_waiting: bad }), undefined, JSON.stringify(bad));
  }
  const { handoffs_waiting: _gone, ...without } = good();
  assert.equal(parseSession(without), undefined);
});

test("a tenant that is not SYNTHETIC reads as not synthetic and never the reverse (SR/EL on noema#1774: a missing class is REAL)", () => {
  assert.equal(parseSession({ ...good(), tenant: { name: "Real tenant", synthetic: false } })?.tenant.synthetic, false);
  for (const synthetic of [undefined, null, "SYNTHETIC", "REAL", 1, 0]) {
    const tenant = synthetic === undefined ? { name: "Tenant" } : { name: "Tenant", synthetic };
    assert.equal(parseSession({ ...good(), tenant }), undefined, `synthetic=${String(synthetic)} is no session, so the badge is never guessed`);
  }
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
  assert.deepEqual(SCREEN_ORDER, ["dashboard", "analytics", "capabilities", "approvals", "handoffs", "actions", "health"]);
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

// EL on noema#1685 (AGENT-13): a grouped card number ("4111 1111 1111 1111") must not pass a label. The label guard is the shared digit-run rule, not a run of five adjacent digits: every shared vector
// that the rule refuses is refused as a tenant name, and every vector it accepts (outside the money groups, which a label never carries) is accepted. SYNTHETIC.
const vectors = JSON.parse(await readFile(new URL("../../contracts/fixtures/digit_run_vectors.json", import.meta.url), "utf8")).vectors;
for (const v of vectors) {
  if (v.input.length < 1 || v.input.length > 80) continue;
  if (!v.refused && v.group.startsWith("money_")) continue;
  test(`REQ-UI-003: a label gives the verdict of the shared digit-run vector ${v.name}`, () => {
    const s = parseSession({ ...good(), tenant: { name: v.input, synthetic: true } });
    assert.equal(s === undefined, v.refused, v.proves);
  });
}

test("a grouped card number is no tenant name and no signed-in label", () => {
  for (const text of ["4111 1111 1111 1111", "4111-1111-1111-1111", "4111.1111.1111.1111", "Paid 4111_1111_1111_1111"]) {
    assert.equal(parseSession({ ...good(), tenant: { name: text, synthetic: true } }), undefined, text);
    assert.equal(parseSession({ ...good(), signed_in_as: text }), undefined, text);
  }
});
