import test from "node:test";
import assert from "node:assert/strict";
import { readFile, readdir } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { EvidencePanel } from "../build/js/evidence-panel.js";
import { EvidenceResult } from "../build/js/evidence-access.js";

test("A524: 403 and 404 use one generic response without role or view names", () => {
  const forbidden = renderToStaticMarkup(createElement(EvidenceResult, { status: 403 }));
  const missing = renderToStaticMarkup(createElement(EvidenceResult, { status: 404 }));
  assert.equal(forbidden, missing);
  assert.match(forbidden, /This is unavailable\./);
  assert.doesNotMatch(forbidden.replace(/<[^>]+>/gu, ""), /role|audit|ops|record|evidence|access/iu);
});

test("A524: denied responses never render supplied content; 200 uses the validated panel", async () => {
  const value = await load("no_events");
  for (const status of [403, 404]) {
    assert.doesNotMatch(renderToStaticMarkup(createElement(EvidenceResult, { status, reconstruction: value })), /Record|Verified/u);
  }
  assert.match(renderToStaticMarkup(createElement(EvidenceResult, { status: 200, reconstruction: value })), /Record/u);
});
import { scanVisibleText } from "../build/js/privacy.js";

const load = async (name) => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/reconstruction.v5/${name}.json`, import.meta.url), "utf8"));

test("REQ-UI-003: every committed synthetic reconstruction renders without exposing references", async () => {
  const root = new URL("../../contracts/fixtures/valid/reconstruction.v5/", import.meta.url);
  const files = (await readdir(root)).filter((file) => file.endsWith(".json"));
  assert.ok(files.length > 0);
  for (const file of files) {
    const value = JSON.parse(await readFile(new URL(file, root), "utf8"));
    const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
    assert.match(html, /<h2>Record<\/h2>/, file);
    assert.doesNotMatch(html, /This evidence is unavailable/, file);
    assert.ok(!html.includes(value.tenant_id), file);
    assert.ok(!html.includes(value.correlation_id), file);
    assert.ok(!html.includes(value.chain.head_hash), file);
    assert.deepEqual(scanVisibleText(html), [], file);
  }
});

test("REQ-UI-003 POC-FR-17: the audit evidence view presents the supplied record-chain status", async () => {
  const value = await load("full_write_case");
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  assert.deepEqual(scanVisibleText(html), []);
  assert.match(html, /record/i);
  assert.match(html, /Record verified/);
  assert.equal((html.match(/Record verified/g) ?? []).length, 1);
  assert.doesNotMatch(html, /Verdict:/);
  assert.doesNotMatch(html, /Verified/);
  assert.ok(!html.includes(value.tenant_id));
  assert.ok(!html.includes(value.chain.head_hash));
});

test("REQ-UI-003: an unverified chain is refused by the reconstruction contract", async () => {
  const value = await load("no_events");
  const verified = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  const unverified = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: { ...value, chain: { ...value.chain, verified: false } } }));
  assert.deepEqual(scanVisibleText(verified), []);
  assert.deepEqual(scanVisibleText(unverified), []);
  assert.doesNotMatch(verified, />Verified</i);
  assert.doesNotMatch(unverified, />Verified</i);
  assert.match(unverified, /This evidence is unavailable/i);
});

test("A491: parsing a chain without an achieved backend verdict never shows Verified", async () => {
  for (const name of ["no_events", "clarification_only"]) {
    const value = await load(name);
    const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
    assert.doesNotMatch(html, />Verified</i, name);
    assert.deepEqual(scanVisibleText(html), []);
  }
  const pending = await load("full_write_case");
  pending.sections.find((section) => section.kind === "VERIFICATION").items[0].facts.verdict = "PENDING_EXTERNAL";
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: pending }));
  assert.doesNotMatch(html, />Verified</i);
  assert.deepEqual(scanVisibleText(html), []);
});

test("REQ-UI-003 POC-FR-17: reconstruction sections and masked explanation are presented", async () => {
  const value = await load("full_write_case");
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  for (const heading of ["Who", "Request", "Clarification", "Resolution", "Observed state", "Policy", "Authority", "Decision", "Action", "Downstream result", "Verification", "Explanation"]) {
    assert.ok(html.includes(`>${heading}</h3>`), heading);
  }
  const explanation = value.sections.find((section) => section.kind === "EXPLANATION").items[0].facts.text;
  assert.ok(html.includes(explanation));
  assert.ok(!html.includes(value.sections.find((section) => section.kind === "RESOLUTION").items[0].facts.resolved_target));
  assert.deepEqual(scanVisibleText(html), []);
});

test("REQ-UI-003: audit reader sees supplied decision, grant, execution and outcome without raw references", async () => {
  const value = await load("full_write_case");
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  assert.match(html, /Decision: Allowed/);
  assert.match(html, /Execution: Acknowledged/);
  assert.match(html, /Grant: Valid/);
  assert.match(html, /Candidates: 1/);
  assert.equal((html.match(/Record verified/g) ?? []).length, 1);
  assert.doesNotMatch(html, /Verdict:/);
  assert.doesNotMatch(html, /Verified/);
  assert.ok(!html.includes(value.sections.find((section) => section.kind === "RESOLUTION").items[0].facts.resolved_target));
  assert.deepEqual(scanVisibleText(html), []);
});

test("REQ-UI-003: unsafe explanation digits cause refusal before rendering", async () => {
  const value = await load("full_write_case");
  value.sections.find((section) => section.kind === "EXPLANATION").items[0].facts.text = "Account 12345";
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  assert.match(html, /This evidence is unavailable/i);
  assert.ok(!html.includes("12345"));
  assert.deepEqual(scanVisibleText(html), []);
});

test("REQ-UI-003: malformed conditional reconstruction fixtures are never presented as verified", async () => {
  const root = new URL("../../contracts/fixtures/invalid/reconstruction.v5/", import.meta.url);
  const names = ["sections_out_of_order.json", "decision_outcome_unknown_value.json", "execution_state_succeeded.json", "action_without_grant_state.json", "grant_state_unknown_value.json", "claim_without_bound_status.json", "claim_status_not_a_fact_status.json", "claim_text_empty.json"];
  for (const name of names) {
    const value = JSON.parse(await readFile(new URL(name, root), "utf8"));
    const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
    assert.match(html, /This evidence is unavailable/i, name);
    assert.doesNotMatch(html, />Verified</i, name);
    assert.deepEqual(scanVisibleText(html), [], name);
  }
});


test("A595/A600 REQ-UI-003: audit view shows one Record verified line only from chain.verified", async () => {
  const value = await load("full_write_case");
  const verification = value.sections.find((section) => section.kind === "VERIFICATION");
  verification.items.push({
    ...verification.items[0],
    facts: { ...verification.items[0].facts, verdict: "PENDING_EXTERNAL" },
  });
  // A timeline verdict is descriptive event text, not the chain verification authority.
  value.timeline = value.timeline.filter((entry) => entry.event_type !== "VERDICT");
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  assert.equal((html.match(/Record verified/g) ?? []).length, 1);
  assert.match(html, /Record verified/);
  assert.doesNotMatch(html, /Verdict:/);
  assert.doesNotMatch(html, /Verified(?!\s)/);
  assert.deepEqual(scanVisibleText(html), []);

  const refused = { ...value, chain: { ...value.chain, verified: false } };
  const refusedHtml = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: refused }));
  assert.match(refusedHtml, /This evidence is unavailable/i);
  assert.doesNotMatch(refusedHtml, /Record verified/);
  assert.doesNotMatch(refusedHtml, /Verdict:/);
  assert.deepEqual(scanVisibleText(refusedHtml), []);
});

// A1681 (REQ-UI-003, REQ-AUD-003): the evidence panel reads reconstruction.v5, so the Record of a Mode 2 correlation (a record-event.v6 PROPOSAL_RECEIVED beside v3 events) renders,
// and its REQUEST shows no identifier, hash or internal code. SYNTHETIC data only (AGENT-25).
const mode2 = async () => {
  const value = await load("full_write_case");
  value.schema_version = "5.0";
  value.events[0] = { ...value.events[0], schema_version: "6.0", event_type: "PROPOSAL_RECEIVED", object_ref: "prp_01JF00000ABCDEFGHJKMNPQRST" };
  value.timeline[0] = { ...value.timeline[0], event_type: "PROPOSAL_RECEIVED", text: "Proposal received" };
  const request = value.sections.find((section) => section.kind === "REQUEST");
  request.items = [{ record_event_id: value.events[0].event_id, object_ref: "prp_01JF00000ABCDEFGHJKMNPQRST", basis: "PRINCIPAL_ACTION",
    facts: { proposal_id: "prp_01JF00000ABCDEFGHJKMNPQRST", request_id: "req_SYNTH01", agent_id: "agt_SYNTH01", kid: "agk_SYNTH01", delegation_ref: "dlg_SYNTH01", capability_id: "synth.cap.move_to_review" } }];
  return value;
};

test("A1681: a Mode 2 correlation's reconstruction (v5) renders, verified, without its identifiers", async () => {
  const value = await mode2();
  const html = renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value }));
  assert.doesNotMatch(html, /This evidence is unavailable/);
  assert.match(html, /<h3>Request<\/h3>/);
  assert.match(html, /Record verified/);
  for (const id of Object.values(value.sections.find((section) => section.kind === "REQUEST").items[0].facts)) assert.ok(!html.includes(id), id);
  assert.ok(!html.includes("PROPOSAL_RECEIVED"));
  assert.deepEqual(scanVisibleText(html), []);
});

test("A1681: a body that is not reconstruction major 5 is refused by the panel", async () => {
  const value = await mode2();
  value.schema_version = "1.0";
  assert.match(renderToStaticMarkup(createElement(EvidencePanel, { reconstruction: value })), /This evidence is unavailable/);
});
