import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { createElement as h } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { CONTROL_WORDS, EXECUTION_STATE_HELP, EXECUTION_STATE_WORDS } from "../build/console/labels.js";
import { CONTROL_KINDS, EXECUTION_STATES, decisionBody, loadHeld, nextFocus, parseHeldAction, parseHeldResult, reasonProblem, sendHeld } from "../build/console/held.js";
import { HeldDialog, HeldSummary } from "../build/console/held-view.js";

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017; INV-04, INV-07, INV-12, AGENT-13, AGENT-15; WCAG 2.2 AA; the Steward's O9 of docs#485; A2381): the page's view of console-held-action.v1,
// console-held-decision.v1 and console-held-result.v1. The page shows what the backend returned and sends the operator's decision; it computes nothing: no permission, no allowed or not allowed, no state
// machine. The hand written parsers are held to the contracts by their own fixtures. SYNTHETIC values.

const fixtures = (kind, name) => {
  const dir = new URL(`../../contracts/fixtures/${kind}/${name}/`, import.meta.url);
  return readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir), "utf8"))]);
};
const valid = (name, f) => JSON.parse(readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${f}.json`, import.meta.url), "utf8"));
const schema = (name) => JSON.parse(readFileSync(new URL(`../../contracts/schemas/${name}.v1.json`, import.meta.url), "utf8"));
const held = (f) => parseHeldAction(valid("console-held-action", f));

for (const [name, parse] of [["console-held-action", parseHeldAction], ["console-held-result", parseHeldResult]]) {
  test(`every valid ${name} fixture is read, and every invalid one is no answer`, () => {
    const ok = fixtures("valid", name);
    assert.ok(ok.length >= 2);
    for (const [f, doc] of ok) assert.notEqual(parse(doc), undefined, `${name}/${f} must parse`);
    const bad = fixtures("invalid", name);
    assert.ok(bad.length >= 3);
    for (const [f, doc] of bad) assert.equal(parse(doc), undefined, `${name}/${f} must not parse`);
  });
}

test("the five states of the contract are the five the page has words for, and no more", () => {
  const states = schema("console-held-action").properties.execution_state.enum;
  assert.deepEqual([...EXECUTION_STATES], states);
  assert.equal(states.length, 5);
  assert.deepEqual(Object.keys(EXECUTION_STATE_WORDS).sort(), [...states].sort());
  assert.deepEqual(Object.keys(EXECUTION_STATE_HELP).sort(), [...states].sort());
  const kinds = schema("console-held-action").properties.controls.items.properties.kind.enum;
  assert.deepEqual([...CONTROL_KINDS], kinds);
  assert.deepEqual(Object.keys(CONTROL_WORDS).sort(), [...kinds].sort());
});

test("every state word is plain: no internal code, no customer-service word, each different", () => {
  const banned = /customer|ticket|\bcase\b|\bagent\b|escalat|complaint|investigation|resolution|queue/iu;
  const all = [...Object.values(EXECUTION_STATE_WORDS), ...Object.values(EXECUTION_STATE_HELP), ...Object.values(CONTROL_WORDS)];
  for (const w of all) {
    assert.ok(w.length >= 3, w);
    assert.doesNotMatch(w, /_/u, `${w} holds an underscore`);
    assert.notEqual(w, w.toUpperCase(), `${w} is a code`);
    assert.doesNotMatch(w, banned, w);
    assert.doesNotMatch(w, /[0-9]{5}/u);
  }
  assert.equal(new Set(Object.values(EXECUTION_STATE_WORDS)).size, 5);
  assert.deepEqual(CONTROL_WORDS, { OVERRIDE: "Override", REFUSE: "Refuse", RECHECK: "Re-check now", RECORD_OUTCOME: "Record outcome" });
});

const noCodes = (markup) => {
  for (const code of [...EXECUTION_STATES, ...CONTROL_KINDS, "HAPPENED", "DID_NOT_HAPPEN", "hold_version", "hv_0123"]) assert.equal(markup.includes(code), false, `${code} is drawn`);
};

test("a hold that can be overridden shows its state in words, the reason, and Override and Refuse as buttons", () => {
  const m = renderToStaticMarkup(h(HeldSummary, { held: held("overridable"), onChoose: () => {} }));
  assert.match(m, new RegExp(EXECUTION_STATE_WORDS.NOT_SENT, "u"));
  assert.match(m, /The balance read is older than the freshness limit/u);
  assert.match(m, /<button[^>]*>Override<\/button>/u);
  assert.match(m, /<button[^>]*>Refuse<\/button>/u);
  assert.doesNotMatch(m, /disabled/u);
  assert.doesNotMatch(m, /Re-check now|Record outcome/u);
  noCodes(m);
});

test("an override the backend says is not allowed is disabled, with the backend's reason beside it, and Refuse is still there", () => {
  const m = renderToStaticMarkup(h(HeldSummary, { held: held("override_not_allowed"), onChoose: () => {} }));
  assert.match(m, /<button[^>]*disabled=""[^>]*>Override<\/button>/u);
  assert.match(m, /This action is prohibited, so an override is not available\./u);
  assert.match(m, /<button[^>]*>Refuse<\/button>/u);
  assert.doesNotMatch(m, /<button[^>]*disabled=""[^>]*>Refuse/u);
});

test("a hold whose result is unknown shows Re-check now and Record outcome, never Override or Refuse, and the advice", () => {
  const m = renderToStaticMarkup(h(HeldSummary, { held: held("sent_result_unknown"), onChoose: () => {} }));
  assert.match(m, /<button[^>]*>Re-check now<\/button>/u);
  assert.match(m, /<button[^>]*>Record outcome<\/button>/u);
  assert.doesNotMatch(m, /Override|Refuse/u);
  assert.match(m, /Do not send this action again until its result is known\./u);
  assert.match(m, new RegExp(EXECUTION_STATE_WORDS.SENT_RESULT_UNKNOWN, "u"));
  noCodes(m);
});

test("a page that is given an override on an unknown result by a faulty backend shows none (the parser refuses it)", () => {
  const doc = valid("console-held-action", "sent_result_unknown");
  doc.controls.push({ kind: "OVERRIDE", enabled: true, disabled_reason: null });
  assert.equal(parseHeldAction(doc), undefined);
});

test("each of the five states is drawn with its own words and none with a code", () => {
  const seen = new Set();
  for (const state of EXECUTION_STATES) {
    const doc = valid("console-held-action", state === "SENT_RESULT_UNKNOWN" ? "sent_result_unknown" : "overridable");
    doc.execution_state = state;
    if (state === "VERIFIED_HAPPENED" || state === "VERIFIED_DID_NOT_HAPPEN") { doc.controls = []; doc.hold_reason = null; }
    const p = parseHeldAction(doc);
    assert.notEqual(p, undefined, state);
    const m = renderToStaticMarkup(h(HeldSummary, { held: p, onChoose: () => {} }));
    assert.match(m, new RegExp(EXECUTION_STATE_WORDS[state], "u"), state);
    assert.match(m, new RegExp(EXECUTION_STATE_HELP[state].slice(0, 30), "u"), state);
    noCodes(m);
    seen.add(EXECUTION_STATE_WORDS[state]);
  }
  assert.equal(seen.size, 5);
});

test("words from the backend are drawn as text: markup in a hold reason or in evidence is not markup", () => {
  const doc = valid("console-held-action", "overridable");
  doc.hold_reason = `<img src=x onerror="alert(1)"> and <script>x</script>`;
  doc.evidence = [{ label: "<b>bold</b>", value_masked: "</td><i>x</i>" }];
  const p = parseHeldAction(doc);
  const m = renderToStaticMarkup(h(HeldSummary, { held: p, onChoose: () => {} }));
  assert.doesNotMatch(m, /<img|<script|<b>|<i>/u);
  assert.match(m, /&lt;img src=x onerror=/u);
});

const dialog = (f, kind, extra = {}) => renderToStaticMarkup(h(HeldDialog, { held: held(f), kind, busy: false, result: null, problem: null, onSubmit: () => {}, onClose: () => {}, ...extra }));

test("the popup is an accessible dialog that shows the exact action, target, hold reason and evidence as the backend sent them", () => {
  const m = dialog("overridable", "OVERRIDE");
  assert.match(m, /role="dialog"/u);
  assert.match(m, /aria-modal="true"/u);
  assert.match(m, /aria-labelledby="held-title"/u);
  assert.match(m, /id="held-title"[^>]*>Override</u);
  for (const text of ["Move a bounded amount between two of the enterprise&#x27;s own accounts", "••••1234", "The balance read is older than the freshness limit, so Noema cannot act on it.", "Latest balance read", "Read taken", "Two minutes ago"]) assert.ok(m.includes(text), text);
  assert.match(m, /<textarea[^>]*required=""/u);
  assert.match(m, /<label[^>]*for="held-reason"[^>]*>Your reason/u);
  assert.match(m, /<button[^>]*>Cancel<\/button>/u);
  noCodes(m);
});

test("a refusal asks for a reason; a recorded outcome asks for a reason and what was seen; a re-check asks for nothing", () => {
  assert.match(dialog("overridable", "REFUSE"), /id="held-title"[^>]*>Refuse</u);
  const rec = dialog("sent_result_unknown", "RECORD_OUTCOME");
  assert.match(rec, /<textarea/u);
  assert.match(rec, /type="radio"/u);
  assert.match(rec, /It happened/u);
  assert.match(rec, /It did not happen/u);
  assert.match(rec, /not a check by Noema/u);
  const re = dialog("sent_result_unknown", "RECHECK");
  assert.doesNotMatch(re, /<textarea|type="radio"/u);
  assert.match(re, /read-only/u);
});

test("the popup says that a problem with the reason is the backend's, and shows a result in the backend's words", () => {
  assert.match(dialog("overridable", "REFUSE", { problem: "Say why in your own words." }), /role="alert"[^>]*>Say why in your own words\./u);
  assert.match(dialog("overridable", "REFUSE", { result: { kind: "refused", text: "The hold changed after you opened it." } }), /The hold changed after you opened it\./u);
  assert.match(dialog("overridable", "REFUSE", { result: { kind: "unknown" } }), /could not confirm/iu);
  assert.match(dialog("overridable", "OVERRIDE", { busy: true }), /<button[^>]*disabled=""[^>]*>Working/u);
});

test("an empty or blank reason is a UX note only, and the body of a decision carries nothing the page could claim", () => {
  assert.notEqual(reasonProblem(""), null);
  assert.notEqual(reasonProblem("   \n\t"), null);
  assert.equal(reasonProblem("Checked by hand."), null);
  const hv = "hv_0123456789abcdefABCDEF";
  assert.deepEqual(decisionBody("OVERRIDE", hv, "  Checked.  ", null), { schema_version: "1.0", hold_version: hv, decision: "OVERRIDE", reason: "Checked.", observed: null });
  assert.deepEqual(decisionBody("RECHECK", hv, "ignored", null), { schema_version: "1.0", hold_version: hv, decision: "RECHECK", reason: null, observed: null });
  assert.deepEqual(decisionBody("RECORD_OUTCOME", hv, "Seen.", "HAPPENED"), { schema_version: "1.0", hold_version: hv, decision: "RECORD_OUTCOME", reason: "Seen.", observed: "HAPPENED" });
  for (const k of CONTROL_KINDS) assert.deepEqual(Object.keys(decisionBody(k, hv, "x", k === "RECORD_OUTCOME" ? "HAPPENED" : null)), ["schema_version", "hold_version", "decision", "reason", "observed"]);
});

test("the focus stays inside the popup: Tab on the last control goes to the first, Shift+Tab on the first to the last, Escape closes", () => {
  assert.equal(nextFocus("Tab", false, 2, 3), 0);
  assert.equal(nextFocus("Tab", false, 0, 3), null);
  assert.equal(nextFocus("Tab", true, 0, 3), 2);
  assert.equal(nextFocus("Tab", true, 1, 3), null);
  assert.equal(nextFocus("Tab", false, -1, 3), 0);
  assert.equal(nextFocus("Enter", false, 2, 3), null);
  assert.equal(nextFocus("Tab", false, 0, 0), null);
});

const reply = (status, body) => ({ status, text: async () => (typeof body === "string" ? body : JSON.stringify(body)) });

test("a decision is sent once, with the CSRF value and no token, and the answer is read in the backend's words", async () => {
  const calls = [];
  const f = async (path, init) => { calls.push([path, init]); return reply(200, valid("console-held-result", "recorded")); };
  const body = decisionBody("OVERRIDE", "hv_0123456789abcdefABCDEF", "Checked.", null);
  const r = await sendHeld(f, "csrf-value", "inv_a1b2c3", body);
  assert.equal(r.status, "ok");
  assert.equal(r.value.result, "RECORDED");
  assert.match(r.value.text, /Your override is recorded/u);
  assert.equal(calls.length, 1);
  assert.equal(calls[0][0], "/console/v1/actions/inv_a1b2c3/hold");
  assert.equal(calls[0][1].method, "POST");
  assert.equal(calls[0][1].headers["X-Noema-CSRF"], "csrf-value");
  assert.deepEqual(JSON.parse(calls[0][1].body), body);
  assert.doesNotMatch(JSON.stringify(calls[0][1]), /token|tenant|allowed|usr_/iu);
});

test("a decision whose answer is not clear is never sent again: a server error, a bad body and a lost connection each say unknown", async () => {
  for (const make of [() => reply(503, { error: {} }), () => reply(200, "not json"), () => reply(200, { schema_version: "1.0", result: "RECORDED", code: "NOT_HELD", text: "x" }), () => { throw new Error("lost"); }]) {
    let n = 0;
    const r = await sendHeld(async () => { n += 1; return make(); }, "c", "inv_a1b2c3", decisionBody("REFUSE", "hv_0123456789abcdefABCDEF", "No.", null));
    assert.equal(r.status, "unavailable");
    assert.equal(n, 1);
  }
  assert.equal((await sendHeld(async () => reply(401, ""), "c", "inv_a1b2c3", {})).status, "signedOut");
  assert.equal((await sendHeld(async () => reply(404, ""), "c", "inv_a1b2c3", {})).status, "gone");
});

test("the hold is read with the session cookie only and an address that holds only the action's reference", async () => {
  const calls = [];
  const r = await loadHeld(async (p, i) => { calls.push([p, i]); return reply(200, valid("console-held-action", "overridable")); }, "inv_a1b2c3");
  assert.equal(r.status, "ok");
  assert.equal(calls[0][0], "/console/v1/actions/inv_a1b2c3/hold");
  assert.equal(calls[0][1].credentials, "same-origin");
  assert.equal((await loadHeld(async () => reply(404, ""), "inv_a1b2c3")).status, "gone");
  assert.equal((await loadHeld(async () => reply(200, valid("console-held-action", "overridable")), "inv_other99")).status, "failed", "an answer about another action is no answer");
  assert.equal((await loadHeld(async () => reply(503, ""), "inv_a1b2c3")).status, "failed");
});
