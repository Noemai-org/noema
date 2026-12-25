import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { parseActionBegin, parseActionResult, parseHandoffList, waitingText } from "../build/console/handoffs.js";

// UI-08 slice 3 (REQ-UI-003, AGENT-13, AGENT-15; A2043 to A2050): the page's view of console-handoff-list.v1 and the action responses. The page shows only what the backend verified, in its words. The hand
// written parsers are held to the contracts by the contracts' own fixtures: every valid fixture parses, and every invalid one is no answer at all. SYNTHETIC values.

const fixtures = (kind, name) => {
  const dir = new URL(`../../contracts/fixtures/${kind}/${name}/`, import.meta.url);
  return readdirSync(dir).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir), "utf8"))]);
};

for (const [name, parse] of [["console-handoff-list", parseHandoffList], ["console-action-result", parseActionResult], ["console-action-begin", parseActionBegin]]) {
  test(`every valid ${name} fixture is read, and every invalid one is no answer`, () => {
    const valid = fixtures("valid", name);
    assert.ok(valid.length >= 1);
    for (const [f, doc] of valid) assert.notEqual(parse(doc), undefined, `${name}/${f} must parse`);
    const invalid = fixtures("invalid", name);
    assert.ok(invalid.length >= 3);
    for (const [f, doc] of invalid) assert.equal(parse(doc), undefined, `${name}/${f} must not parse`);
  });
}

const waiting = () => JSON.parse(readFileSync(new URL("../../contracts/fixtures/valid/console-handoff-list/waiting.json", import.meta.url), "utf8"));

test("a waiting handoff is read with its age, its reason in words, its masked target and the number waiting", () => {
  const l = parseHandoffList(waiting());
  assert.equal(l?.waiting, 1);
  assert.equal(l?.items.length, 1);
  const it = l.items[0];
  assert.equal(it.stateText, "Waiting to be opened");
  assert.equal(it.state, "WAITING_TO_BE_OPENED");
  assert.equal(it.ageText, "1 minute");
  assert.equal(it.reason, "The evidence disagreed, so a person must look.");
  assert.deepEqual(it.target, { confirmed: true, text: "****8213" });
  assert.equal(it.canOpen, true);
  assert.equal(it.opened, null);
});

test("a target that is not confirmed says so and holds no reference", () => {
  const doc = waiting();
  doc.items[0].target = { confirmed: false, reference_masked: null, text: "not confirmed" };
  const it = parseHandoffList(doc).items[0];
  assert.deepEqual(it.target, { confirmed: false, text: "not confirmed" });
});

test("a reason the pack has no words for is null, never a code", () => {
  const doc = waiting();
  doc.items[0].reason = null;
  assert.equal(parseHandoffList(doc).items[0].reason, null);
});

test("a list with a member nobody defined is no list: no channel, no queue, no assignee, no priority", () => {
  for (const extra of [{ channel: "x" }, { queue: "q" }, { assigned_to: "me" }, { priority: "high" }, { delivery: { status: "SENDING" } }]) {
    const doc = waiting();
    Object.assign(doc.items[0], extra);
    assert.equal(parseHandoffList(doc), undefined, JSON.stringify(extra));
  }
  const top = waiting();
  top.closed = true;
  assert.equal(parseHandoffList(top), undefined);
});

test("the rules that tie the state to the rest hold in the page too", () => {
  const cases = {
    "a waiting handoff that was opened": (d) => { d.items[0].opened = { at: "2026-12-25T08:59:00Z", by: "You" }; },
    "a waiting handoff in SHADOW": (d) => { d.items[0].mode = "SHADOW"; d.items[0].would_have = true; },
    "an opened state with nobody who opened it": (d) => { d.items[0].state = "OPENED"; d.items[0].can_open = false; },
    "a handoff that can be opened but is not waiting": (d) => { d.items[0].state = "OPENED"; d.items[0].opened = { at: "2026-12-25T08:59:00Z", by: "You" }; },
    "a negative age": (d) => { d.items[0].age.seconds = -1; },
    "a count that is not a count": (d) => { d.waiting = "1"; },
    "a returned number that is not the number of items": (d) => { d.page.returned = 5; },
  };
  for (const [name, edit] of Object.entries(cases)) {
    const d = waiting();
    edit(d);
    assert.equal(parseHandoffList(d), undefined, name);
  }
});

test("the count waiting says a number, or that it is not available, and never a zero it did not read", () => {
  assert.equal(waitingText(3), "Handoffs waiting: 3");
  assert.equal(waitingText(0), "Handoffs waiting: 0");
  assert.equal(waitingText(null), "Handoffs waiting: not available");
});

test("a result of an action is opened, already opened or refused in the backend's words", () => {
  const ok = fixtures("valid", "console-action-result");
  const by = Object.fromEntries(ok.map(([f, d]) => [f, parseActionResult(d)]));
  assert.equal(by["opened.json"].result, "OPENED");
  assert.equal(by["already_opened.json"].result, "ALREADY_OPENED");
  assert.match(by["refused_shadow.json"].refusalText, /SHADOW/u);
  assert.equal(by["refused_shadow.json"].opened, null);
});
