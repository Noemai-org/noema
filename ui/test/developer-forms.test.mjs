import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, existsSync } from "node:fs";
import { REGISTRY } from "../build/developer/registry.js";
import { renderPage } from "../build/developer/render.js";
import { FORMS, SUITE_IDS, buildRequest, interpret } from "../build/developer/forms-core.js";
import { loadCopy, loadData } from "../scripts/load-developer.mjs";

// DPT-03 (REQ-DPT-003; design v3.2 sections 9, 10; E18, E23, E29, E34): the sandbox forms. They send to the real routes and read the real answers (the fixtures are the Go routes' own output, pinned by a Go test).
const copy = loadCopy();
const data = loadData();
const dark = { name: "dark", tokensHref: "/tokens.css", partsHref: "/parts.css" };
const fixtures = JSON.parse(readFileSync("developer/data/api-fixtures.json", "utf8")).fixtures;
const fx = (n) => { const f = fixtures.find((x) => x.name === n); assert.ok(f, `no fixture ${n}`); return f; };
const page = (id) => renderPage(REGISTRY.find((s) => s.id === id), "normal", copy, data, dark);
const WHERE = { validate: "operation-contracts", attack: "sandbox-break", conformance: "sandbox-conformance", readiness: "sandbox-conformance", attest: "sandbox-conformance", qualify: "sandbox-conformance", run: "sandbox-scenarios", reset: "sandbox-faults", fault: "sandbox-faults", sign: "sandbox-run", receipts: "sandbox-request", held: "sandbox-requests", heldlist: "sandbox-requests" };

test("the thirteen forms exist on their screens with a label for every field, a submit button and a status region", () => {
  assert.deepEqual(Object.keys(FORMS).sort(), ["attack", "attest", "conformance", "fault", "held", "heldlist", "qualify", "readiness", "receipts", "reset", "run", "sign", "validate"]);
  for (const [form, screen] of Object.entries(WHERE)) {
    const html = page(screen);
    const m = html.match(new RegExp(`<form[^>]*data-form="${form}"[\\s\\S]*?</form>`));
    assert.ok(m, `${screen} has no ${form} form`);
    const f = m[0];
    assert.match(f, /<button type="submit"/);
    assert.match(f, /role="status"/);
    for (const id of [...f.matchAll(/<(?:input|textarea|select)[^>]*\bid="([^"]+)"/g)].map((x) => x[1])) assert.match(f, new RegExp(`<label[^>]*for="${id}"`), `field ${id} has no label`);
    for (const state of ["ok", "refused", "denied", "unavailable", "too_large", "not_found", "unreadable", "signed_out", "busy"]) assert.match(f, new RegExp(`data-msg-${state.replace("_", "-")}="`), `${form} has no message for ${state}`);
    assert.match(html, /<script type="module" src="\/forms\.js">/);
  }
  assert.doesNotMatch(page("landing"), /<script/);
});

test("a form never carries a credential, a token or a production target", () => {
  for (const screen of new Set(Object.values(WHERE))) for (const f of page(screen).match(/<form[\s\S]*?<\/form>/g) ?? []) assert.doesNotMatch(f, /Bearer|api[_-]?key|secret|password|value="production"/i);
});

test("buildRequest: empty input sends nothing; good input builds exactly the body the route reads", () => {
  assert.equal(buildRequest("validate", { document: "   " }).ok, false);
  assert.equal(buildRequest("attack", { deployment_id: "" }).ok, false);
  assert.equal(buildRequest("nope", {}).ok, false);
  const v = buildRequest("validate", { document: '{"a":1}' });
  assert.deepEqual([v.ok, v.route, v.body], [true, "/sandbox/api/v1/validate/operation-contract", '{"a":1}']);
  const a = buildRequest("attack", { deployment_id: " dep_sbx " });
  assert.deepEqual(JSON.parse(a.body), { deployment_id: "dep_sbx" });
  assert.equal(a.route, "/sandbox/api/v1/attacks");
  const r = buildRequest("readiness", { deployment_id: "dep_sbx", read: "passed", ask: "passed", act: "passed", unknown: "passed" });
  assert.deepEqual(Object.keys(JSON.parse(r.body)).sort(), ["act", "ask", "deployment_id", "read", "unknown"], "a form never sends run_by");
  const c = buildRequest("conformance", { statuses: { schema: "passed", write_boundary: "blocked" } });
  assert.deepEqual(JSON.parse(c.body), { results: [{ suite: "schema", status: "passed" }, { suite: "write_boundary", status: "blocked" }] });
  assert.equal(buildRequest("conformance", { statuses: { schema: "green" } }).ok, false, "an unknown status is never sent");
});

const EXPECT = {
  "validate-ok": ["ok", "valid"], "validate-missing-section": ["ok", "invalid"], "validate-refused": ["refused", ""], "validate-too-large": ["too_large", ""], "validate-signed-out": ["signed_out", ""],
  "attack-passed": ["ok", "passed"], "attack-unobservable": ["ok", "not_passed"], "attack-production-refused": ["refused", ""], "attack-not-found": ["not_found", ""], "attack-runner-unavailable": ["unavailable", ""],
  "run-passed": ["ok", "run-passed"], "run-failed": ["ok", "run-failed"], "run-blocked": ["refused", ""], "run-unavailable": ["unavailable", ""], "reset-done": ["ok", "reset-done"], "reset-production-refused": ["refused", ""],
  "fault-applied": ["ok", "applied"], "fault-no-producer": ["refused", ""], "sign-done": ["ok", "signed"], "sign-refused": ["refused", ""], "receipts-read": ["ok", "found"], "receipts-none": ["ok", "none"],
  "held-list": ["ok", "listed"], "held-refused": ["ok", "decided"], "held-override-attack": ["refused", ""], "held-step-up": ["denied", ""], "held-not-found": ["not_found", ""],
  "conformance-reported": ["ok", "reported"], "conformance-incomplete": ["ok", "incomplete"], "conformance-pass": ["ok", "pass"], "conformance-refused": ["refused", ""], "readiness-rehearsal": ["ok", "rehearsal"], "readiness-claim-refused": ["refused", ""], "attest-issued": ["ok", "attested"], "attest-not-all-passed": ["refused", ""], "qualify-measured": ["ok", "measured"], "qualify-not-offered": ["refused", ""],
};
test("interpret reads every real answer to the right state and headline", () => {
  assert.equal(Object.keys(EXPECT).length, fixtures.length, "every fixture is covered");
  for (const f of fixtures) {
    const r = interpret(f.form, f.status, JSON.stringify(f.response));
    assert.deepEqual([r.state, r.headline], EXPECT[f.name], f.name);
  }
});

test("E29: an answer that cannot be read, or that has the wrong shape, is never ok and never a pass", () => {
  for (const body of ["", "<html>", "[]", "null", '{"passed":"yes"}']) for (const form of Object.keys(FORMS)) {
    const r = interpret(form, 200, body);
    assert.equal(r.state, "unreadable", `${form} ${body}`);
    assert.notEqual(r.headline, "passed");
  }
  assert.equal(interpret("attack", 200, '{"results":[],"passed":true}').headline, "not_passed", "an empty run is not a pass");
  assert.equal(interpret("attack", 500, "{}").state, "unavailable");
  assert.equal(interpret("attack", 503, "{}").state, "unavailable");
});

test("an error answer shows what happened, what is known, the next step and the reference", () => {
  const r = interpret("attack", 403, JSON.stringify(fx("attack-production-refused").response));
  assert.deepEqual(Object.keys(r.detail).sort(), ["known", "next", "reference", "what"]);
  assert.match(r.detail.reference, /^sbx_/);
});

test("the validator answer lists the missing section by name", () => {
  const r = interpret("validate", 200, JSON.stringify(fx("validate-missing-section").response));
  assert.deepEqual(r.detail.missing, ["acting"]);
});

test("the client script is built and carries no copy", () => {
  assert.ok(existsSync("dist/developer/forms.js") && existsSync("dist/developer/forms-core.js"), "build the portal first");
  assert.doesNotMatch(readFileSync("dist/developer/forms.js", "utf8"), /\b(production|synthetic)\b/i);
});

test("E29: a page never claims an attestation it was not given", () => {
  for (const body of ['{"rehearsal":false}', '{"rehearsal":"yes"}', '{"attested":true}', '{"rehearsal":null}']) assert.equal(interpret("readiness", 200, body).state, "unreadable", body);
});

test("a suite the routes do not know is never sent", () => {
  assert.equal(buildRequest("conformance", { statuses: { not_a_suite: "passed" } }).ok, false);
});

test("the suite ids are the ones the Go package names, in the same order", () => {
  const go = readFileSync("../services/core/sandbox/conformance.go", "utf8");
  const list = go.match(/func Suites\(\) \[\]string \{\s*return \[\]string\{([^}]*)\}/)[1].match(/"([a-z_]+)"/g).map((s) => s.slice(1, -1));
  assert.deepEqual([...SUITE_IDS], list);
});

test("a 200 is never a good state: good is true only when the body itself says it happened (AGENT-21, INV-04)", () => {
  const good = {};
  for (const f of fixtures) good[f.name] = interpret(f.form, f.status, JSON.stringify(f.response)).good;
  assert.deepEqual(Object.entries(good).filter(([, g]) => g).map(([n]) => n).sort(), ["attack-passed", "attest-issued", "conformance-pass", "fault-applied", "held-refused", "readiness-rehearsal", "reset-done", "run-passed", "sign-done", "validate-ok"]);
  assert.equal(interpret("conformance", 200, JSON.stringify({ verdict: "reported", results: [] })).good, false);
  assert.equal(interpret("validate", 200, JSON.stringify({ ok: false, missing: ["a"], unclassified: [], bad_class: [] })).good, false);
});

test("a conformance 'pass' that the list does not show is unreadable, never a pass", () => {
  assert.equal(interpret("conformance", 200, JSON.stringify({ verdict: "pass", results: [{ suite: "schema", status: "passed" }] })).state, "unreadable");
  const ten = SUITE_IDS.slice(0, 10).map((suite) => ({ suite, status: "passed" })).concat([{ suite: SUITE_IDS[10], status: "not_run" }]);
  assert.equal(interpret("conformance", 200, JSON.stringify({ verdict: "pass", results: ten })).state, "unreadable");
});

test("buildRequest for the workspace forms sends exactly what the routes read, and the reader forms send a query and no body", () => {
  assert.deepEqual(JSON.parse(buildRequest("run", { deployment_id: " d ", scenario_id: "valid-workforce" }).body), { deployment_id: "d", scenario_id: "valid-workforce" });
  assert.equal(buildRequest("run", { deployment_id: "d" }).ok, false);
  assert.deepEqual(JSON.parse(buildRequest("reset", { deployment_id: "d" }).body), { deployment_id: "d" });
  assert.deepEqual(JSON.parse(buildRequest("fault", { deployment_id: "d", fault_id: "lagging_reads" }).body), { deployment_id: "d", fault_id: "lagging_reads" });
  const sg = buildRequest("sign", { deployment_id: "d", method: "POST", path: "/v1/proposals", body: "{}" });
  assert.deepEqual(Object.keys(JSON.parse(sg.body)).sort(), ["body", "deployment_id", "method", "path"], "a form never sends a key");
  assert.equal(buildRequest("sign", { deployment_id: "d", method: "DELETE", path: "/v1/proposals", body: "" }).ok, false);
  assert.equal(buildRequest("sign", { deployment_id: "d", method: "POST", path: "https://x.example/", body: "" }).ok, false);
  const rc = buildRequest("receipts", { deployment_id: "d", correlation: "cor 1&x" });
  assert.deepEqual([rc.ok, rc.method, rc.body], [true, "GET", ""]);
  assert.equal(rc.route, "/sandbox/api/v1/receipts?deployment_id=d&correlation=cor%201%26x");
  assert.equal(buildRequest("heldlist", { deployment_id: "d" }).method, "GET");
  const h = buildRequest("held", { deployment_id: "d", held_id: "hld_1", decision: "refuse", reason: " not what I asked " });
  assert.deepEqual(JSON.parse(h.body), { deployment_id: "d", held_id: "hld_1", decision: "refuse", reason: "not what I asked" });
  assert.equal(buildRequest("held", { deployment_id: "d", held_id: "hld_1", decision: "approve" }).ok, false);
  assert.equal(buildRequest("held", { deployment_id: "d", held_id: "", decision: "refuse" }).ok, false);
});

test("a run is read from the answer's own words: an outcome or state outside the named sets is unreadable, never a pass", () => {
  const ok = { status: "passed", outcome: "EXECUTE", exec_state: "VERIFIED_HAPPENED", correlation: "cor_1", scenario_id: "x", deployment_id: "d" };
  assert.equal(interpret("run", 200, JSON.stringify(ok)).good, true);
  for (const bad of [{ ...ok, outcome: "PERFECT" }, { ...ok, exec_state: "DONE" }, { ...ok, status: "green" }, { ...ok, status: "passed", outcome: "EXECUTE", exec_state: "SENT_RESULT_UNKNOWN" }]) {
    const r = interpret("run", 200, JSON.stringify(bad));
    assert.equal(r.good, false, JSON.stringify(bad));
  }
  assert.equal(interpret("run", 200, JSON.stringify({ ...ok, exec_state: "SENT_RESULT_UNKNOWN", status: "passed" })).state, "unreadable", "a pass the state does not support");
});

test("a held action is never offered Override once the page knows it was a detected attack, and 'Sent, result unknown' never offers a send", () => {
  const r = interpret("held", 409, JSON.stringify(fx("held-override-attack").response));
  assert.equal(r.state, "refused");
  const html = page("sandbox-requests");
  assert.match(html, /data-decision="refuse"/);
  assert.match(html, /data-decision="override"/);
  assert.doesNotMatch(page("sandbox-request"), /data-form="send"|name="resend"/i);
});

test("an attestation is claimed only for a Decurrent run that passed all four parts, dated and expiring; every other body is never one (AGENT-21)", () => {
  const ok = { rehearsal: false, config_hash: "h", issued_at: "2027-01-01T00:00:00Z", expires_at: "2027-01-02T00:00:00Z", parts: { read: "passed", ask: "passed", act: "passed", unknown: "passed" } };
  assert.equal(interpret("attest", 200, JSON.stringify(ok)).good, true);
  for (const bad of [{ ...ok, rehearsal: true }, { ...ok, parts: { ...ok.parts, act: "failed" } }, { ...ok, parts: { read: "passed" } }, { ...ok, expires_at: undefined }, { ...ok, issued_at: 5 }, {}]) {
    assert.equal(interpret("attest", 200, JSON.stringify(bad)).good, false, JSON.stringify(bad));
  }
});

test("a qualification is shown only when it is measured, sandbox-only, with a tier of A, B or C and its probes; a tier is never read from anything else (INV-34, AGENT-21)", () => {
  const ok = { measured: true, sandbox_only: true, tier: "B", connector_id: "c1", command: "x", qualified_at: "a", valid_until: "b", observations: { atomic: "held" }, missing: [] };
  const r = interpret("qualify", 200, JSON.stringify(ok));
  assert.equal(r.headline, "measured");
  assert.equal(r.good, false);
  assert.equal(interpret("qualify", 200, JSON.stringify({ ...ok, tier: "A" })).good, true);
  for (const bad of [{ ...ok, measured: false }, { ...ok, sandbox_only: false }, { ...ok, tier: "S" }, { ...ok, tier: undefined }, { ...ok, observations: {} }, { ...ok, observations: "held" }]) {
    assert.equal(interpret("qualify", 200, JSON.stringify(bad)).state, "unreadable", JSON.stringify(bad));
  }
  const b = buildRequest("qualify", { deployment_id: "d", connector_id: " c1 ", command: "fin.cmd.reverse" });
  assert.deepEqual(JSON.parse(b.body), { deployment_id: "d", connector_id: "c1", command: "fin.cmd.reverse" });
  assert.equal(buildRequest("qualify", { deployment_id: "d", connector_id: "", command: "x" }).ok, false);
});
