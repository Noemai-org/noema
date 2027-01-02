import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { createElement as h } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { CONTROL_WORDS, EXECUTION_STATE_HELP, EXECUTION_STATE_WORDS } from "../build/console/labels.js";
import { CONTROL_KINDS, EXECUTION_STATES, beginDecision, decisionBody, loadHeld, nextFocus, parseHeldAction, parseHeldResult, parseHeldStart, reasonProblem, startHeld } from "../build/console/held.js";
import { HeldDialog, HeldSummary } from "../build/console/held-view.js";
import { parseResult } from "../build/console/capabilities.js";
import { resultText } from "../build/console/actions.js";

// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017; INV-04, INV-07, INV-12, AGENT-13, AGENT-15; WCAG 2.2 AA; the Steward's O9 of docs#485; A2381): the page's view of console-held-action.v1,
// console-held-decision.v1, console-held-start.v1 and console-held-result.v2 (A2305: a decision is taken after a sign-in for that exact decision). The page shows what the backend returned and sends the operator's decision; it computes nothing: no permission, no allowed or not allowed, no state
// machine. The hand written parsers are held to the contracts by their own fixtures. SYNTHETIC values.

const fixtures = (kind, name) => {
  const dir = new URL(`../../contracts/fixtures/${kind}/${name}/`, import.meta.url);
  return readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir), "utf8"))]);
};
const valid = (name, f) => JSON.parse(readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${f}.json`, import.meta.url), "utf8"));
const schema = (name) => JSON.parse(readFileSync(new URL(`../../contracts/schemas/${name}.v1.json`, import.meta.url), "utf8"));
const held = (f) => parseHeldAction(valid("console-held-action", f));

for (const [name, parse] of [["console-held-action", parseHeldAction], ["console-held-result.v2", parseHeldResult], ["console-held-start", parseHeldStart]]) {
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
  for (const text of ["Move a bounded amount between two of the enterprise&#x27;s own accounts", "••••1234", "The balance read is older than the freshness limit, so Decurrent cannot act on it.", "Latest balance read", "Read taken", "Two minutes ago"]) assert.ok(m.includes(text), text);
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
  assert.match(rec, /not a check by Decurrent/u);
  const re = dialog("sent_result_unknown", "RECHECK");
  assert.doesNotMatch(re, /<textarea|type="radio"/u);
  assert.match(re, /read-only/u);
});

test("the popup says that a problem with the reason is the backend's, and shows a result in the backend's words", () => {
  assert.match(dialog("overridable", "REFUSE", { problem: "Say why in your own words." }), /role="alert"[^>]*>Say why in your own words\./u);
  assert.match(dialog("overridable", "REFUSE", { result: { kind: "refused", text: "The hold changed after you opened it." } }), /The hold changed after you opened it\./u);
  assert.match(dialog("overridable", "REFUSE", { result: { kind: "going" } }), /Going to your sign-in/u);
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

const HV = "hv_0123456789abcdefABCDEF";

test("a decision is started once, with the CSRF value and no token, and the answer says where to go", async () => {
  const calls = [];
  const f = async (path, init) => { calls.push([path, init]); return reply(200, valid("console-held-start", "redirect_fresh")); };
  const body = decisionBody("OVERRIDE", HV, "Checked.", null);
  const r = await startHeld(f, "csrf-value", "inv_a1b2c3", body);
  assert.equal(r.status, "ok");
  assert.match(r.value.redirect, /^https:\/\/idp\.example\.invalid\//u);
  assert.equal(r.value.fresh, true);
  assert.equal(r.value.refused, null);
  assert.equal(calls.length, 1);
  assert.equal(calls[0][0], "/console/v1/actions/inv_a1b2c3/hold/start");
  assert.equal(calls[0][1].method, "POST");
  assert.equal(calls[0][1].headers["X-Noema-CSRF"], "csrf-value");
  assert.deepEqual(JSON.parse(calls[0][1].body), body);
  assert.doesNotMatch(JSON.stringify(calls[0][1]), /token|tenant|allowed|usr_/iu);
});

test("a start whose answer is not clear is unavailable (nothing was decided, so it may be tried again), and a session that ended or an action that is gone say so", async () => {
  for (const make of [() => reply(503, { error: {} }), () => reply(200, "not json"), () => reply(200, { schema_version: "1.0", result: "REDIRECT", redirect_to: "javascript:alert(1)", fresh_login: true, refused: null }), () => { throw new Error("lost"); }]) {
    const r = await startHeld(async () => make(), "c", "inv_a1b2c3", decisionBody("REFUSE", HV, "No.", null));
    assert.equal(r.status, "unavailable");
  }
  assert.equal((await startHeld(async () => reply(401, ""), "c", "inv_a1b2c3", {})).status, "signedOut");
  assert.equal((await startHeld(async () => reply(404, ""), "c", "inv_a1b2c3", {})).status, "gone");
});

test("beginning a decision sends the browser to the provider exactly where the backend said, once, and never anywhere else", async () => {
  const went = [];
  const f = async () => reply(200, valid("console-held-start", "redirect_fresh"));
  const r = await beginDecision(f, "c", "inv_a1b2c3", decisionBody("OVERRIDE", HV, "Checked.", null), (u) => went.push(u));
  assert.deepEqual(r, { kind: "going" });
  assert.deepEqual(went, [valid("console-held-start", "redirect_fresh").redirect_to]);
  const refused = await beginDecision(async () => reply(200, valid("console-held-start", "refused_state_changed")), "c", "inv_a1b2c3", decisionBody("OVERRIDE", HV, "Checked.", null), (u) => went.push(u));
  assert.equal(refused.kind, "refused");
  assert.match(refused.text, /changed after you opened it/u);
  assert.equal(went.length, 1, "a refusal goes nowhere");
  for (const make of [() => reply(503, ""), () => { throw new Error("lost"); }]) {
    const again = await beginDecision(async () => make(), "c", "inv_a1b2c3", decisionBody("REFUSE", HV, "No.", null), (u) => went.push(u));
    assert.equal(again.kind, "again");
  }
  assert.equal((await beginDecision(async () => reply(401, ""), "c", "inv_a1b2c3", {}, () => {})).kind, "signedOut");
  assert.equal((await beginDecision(async () => reply(404, ""), "c", "inv_a1b2c3", {}, () => {})).kind, "gone");
  assert.equal(went.length, 1);
});

test("a blank reason never reaches the backend: nothing is sent and the browser stays", async () => {
  let n = 0;
  const went = [];
  const r = await beginDecision(async () => { n += 1; return reply(200, valid("console-held-start", "redirect_fresh")); }, "c", "inv_a1b2c3", decisionBody("REFUSE", HV, "   ", null), (u) => went.push(u));
  assert.equal(r.kind, "problem");
  assert.match(r.text, /Say why/u);
  assert.equal(n, 0);
  assert.deepEqual(went, []);
});

test("the popup says the person will be asked to sign in for this decision, and that a re-check only reads", () => {
  assert.match(dialog("overridable", "OVERRIDE"), /sign in again for this decision/u);
  assert.match(dialog("overridable", "REFUSE"), /sign in again for this decision/u);
  assert.match(dialog("sent_result_unknown", "RECORD_OUTCOME"), /sign in again for this decision/u);
  const re = dialog("sent_result_unknown", "RECHECK");
  assert.match(re, /asked to sign in/u);
  assert.doesNotMatch(re, /sign in again/u);
  noCodes(dialog("overridable", "OVERRIDE"));
});

test("while the browser goes to the provider the popup says so and offers no second submit", () => {
  const m = dialog("overridable", "OVERRIDE", { result: { kind: "going" } });
  assert.match(m, /role="status"[^>]*>Going to your sign-in/u);
  assert.doesNotMatch(m, /<button[^>]*type="submit"/u);
});

test("the answer after the return is read as console-held-result.v2 and shown in the backend's words, refused ones as not done", () => {
  const rec = parseResult(valid("console-held-result.v2", "recorded_override"));
  assert.equal(rec.kind, "held");
  assert.deepEqual(resultText(rec), { text: valid("console-held-result.v2", "recorded_override").text, refused: false });
  for (const f of ["refused_step_up", "refused_token_replayed", "refused_token_for_another_decision", "refused_state_changed"]) {
    const r = parseResult(valid("console-held-result.v2", f));
    assert.equal(r.kind, f && "held");
    assert.equal(resultText(r).refused, true, f);
    assert.equal(resultText(r).text, valid("console-held-result.v2", f).text);
  }
  assert.equal(parseResult({ schema_version: "1.0", result: "REFUSED", code: "SOMETHING", text: "x" }), undefined);
  assert.equal(parseResult({ schema_version: "1.0", result: "RECORDED", code: "STEP_UP_REQUIRED", text: "x" }), undefined);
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

test("a start that is not exactly the contract is no answer: a fresh_login that is no boolean, a missing member, a redirect and a refusal together", () => {
  const ok = valid("console-held-start", "redirect_fresh");
  assert.notEqual(parseHeldStart(ok), undefined);
  for (const bad of [{ ...ok, fresh_login: "yes" }, { ...ok, fresh_login: 1 }, { ...ok, refused: { code: "UNAVAILABLE", text: "No." } }, { ...ok, result: "REFUSED" }, { ...ok, result: "DONE" }, { ...ok, schema_version: "2.0" }]) assert.equal(parseHeldStart(bad), undefined);
  const { fresh_login: _gone, ...missing } = ok;
  assert.equal(parseHeldStart(missing), undefined);
  assert.equal(parseHeldStart(null), undefined);
});
