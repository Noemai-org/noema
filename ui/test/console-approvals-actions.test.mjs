import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { approvalText, moneyText, parseApprovalList, parsePacketView } from "../build/console/approvals.js";
import { parseActionItem, parseActionItemList, STAGE_ORDER } from "../build/console/action-items.js";
import { parseResult, parseStart } from "../build/console/capabilities.js";

// UI-08 slice 4 (REQ-UI-003, AGENT-13, AGENT-15, AGENT-21; A1901 items 4 and 6): the page's view of console-approvals-list.v1, approval-packet-view.v1, console-actions-list.v1, console-action-detail.v1 and the answers
// of an approval. The page shows only what the backend verified, in its words. The written parsers are held to the contracts by the contracts' own fixtures: every valid fixture parses, and every invalid
// one is no answer at all. SYNTHETIC values.

const fixtures = (kind, name) => {
  const dir = new URL(`../../contracts/fixtures/${kind}/${name}/`, import.meta.url);
  return readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir), "utf8"))]);
};
const valid = (name, f) => JSON.parse(readFileSync(new URL(`../../contracts/fixtures/valid/${name}/${f}.json`, import.meta.url), "utf8"));

for (const [name, parse] of [["console-approvals-list", parseApprovalList], ["console-actions-list", parseActionItemList], ["console-action-detail", parseActionItem], ["approval-packet-view", parsePacketView]]) {
  test(`every valid ${name} fixture is read, and every invalid one is no answer`, () => {
    const ok = fixtures("valid", name);
    assert.ok(ok.length >= 1);
    for (const [f, doc] of ok) assert.notEqual(parse(doc), undefined, `${name}/${f} must parse`);
    let bad = [];
    try { bad = fixtures("invalid", name); } catch { /* a contract with no invalid folder */ }
    for (const [f, doc] of bad) assert.equal(parse(doc), undefined, `${name}/${f} must not parse`);
  });
}

test("the answers of an approval are read: recorded, and refused in words", () => {
  const ok = parseResult(valid("console-action-result", "approval_recorded"));
  assert.equal(ok?.kind, "approval");
  assert.equal(ok.refused, null);
  const no = parseResult(valid("console-action-result", "approval_refused_expired"));
  assert.equal(no?.kind, "approval");
  assert.equal(no.refused.code, "REQUEST_EXPIRED");
  const doc = valid("console-action-result", "approval_recorded");
  doc.refused = { code: "NOT_WAITING", text: "x" };
  assert.equal(parseResult(doc), undefined, "an applied answer with a refusal is no answer");
});

test("an approval start can be refused as not waiting, expired or not set up", () => {
  for (const code of ["NOT_WAITING", "REQUEST_EXPIRED", "NOT_SET_UP"]) {
    const s = parseStart({ schema_version: "1.0", result: "REFUSED", redirect_to: null, fresh_login: false, refused: { code, text: "This request is not waiting." } });
    assert.equal(s?.refused?.code, code);
  }
});

test("an approval is shown with its real state in its own words and a sent action is never called verified", () => {
  const list = parseApprovalList(valid("console-approvals-list", "waiting"));
  const it = list.items[0];
  assert.equal(it.state, "AWAITING_DECISION");
  assert.ok(it.canAnswer, "a waiting approval can be answered");
  assert.equal(parseApprovalList(valid("console-approvals-list", "verified_after_approval")).items[0].canAnswer, false);
  assert.equal(approvalText("APPROVED_SENT").includes("verified"), false);
  assert.equal(approvalText("APPROVED_NOT_ACHIEVED").includes("_"), false);
  for (const s of ["AWAITING_DECISION", "DECLINED", "EXPIRED", "APPROVED_CHECKING_AGAIN", "APPROVED_SENT", "APPROVED_VERIFIED", "APPROVED_REFUSED_CHANGED", "APPROVED_OUTCOME_UNKNOWN", "APPROVED_NOT_ACHIEVED"]) {
    assert.ok(approvalText(s).length > 0 && !/[_]/u.test(approvalText(s)), s);
  }
});

test("an action has nine stages in a fixed order and money stays in its own currency", () => {
  assert.deepEqual(STAGE_ORDER, ["REQUEST", "UNDERSTANDING", "EVIDENCE", "DECISION", "APPROVAL", "GRANT", "ACTION", "OUTCOME", "PROOF"]);
  const c = parseActionItem(fixtures("valid", "console-action-detail")[0][1]);
  assert.equal(c.stages.length, 9);
  assert.deepEqual(c.stages.map((s) => s.kind), STAGE_ORDER);
  const doc = fixtures("valid", "console-action-detail")[0][1];
  const swapped = structuredClone(doc);
  [swapped.stages[0], swapped.stages[1]] = [swapped.stages[1], swapped.stages[0]];
  assert.equal(parseActionItem(swapped), undefined, "stages out of order are no answer");
});

test("a list that is not exactly its contract is no answer: an extra member, a bad count, a run of five digits", () => {
  const doc = valid("console-approvals-list", "waiting");
  assert.equal(parseApprovalList({ ...doc, tenant_id: "ten_x" }), undefined);
  assert.equal(parseApprovalList({ ...doc, page: { returned: 5, next_cursor: null } }), undefined);
  const digits = structuredClone(doc);
  digits.items[0].summary = "Pay 1234 5678 9012 3456 now";
  assert.equal(parseApprovalList(digits), undefined);
  const actions = fixtures("valid", "console-actions-list")[0][1];
  assert.equal(parseActionItemList({ ...actions, assigned_to: "x" }), undefined);
});

test("an amount is said in words in its own minor units and never as a run of five digits", () => {
  const say = (amount) => moneyText({ amount, currency: "NGN" });
  assert.equal(say(0), "NGN 0 minor units");
  assert.equal(say(999), "NGN 999 minor units");
  assert.equal(say(1000), "NGN 1 thousand minor units");
  assert.equal(say(2000000), "NGN 2 million minor units");
  assert.equal(say(2500000), "NGN 2 million 500 thousand minor units");
  assert.equal(say(1234567890), "NGN 1 billion 234 million 567 thousand 890 minor units");
  for (const n of [1, 99999, 100000, 123456789, 9007199254740991, 1000000001]) assert.equal(/[0-9]{5}/u.test(say(n)), false, String(n));
});
