import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ApprovalPacket } from "../build/js/approval-packet.js";
import { scanVisibleText } from "../build/js/privacy.js";

const packet = JSON.parse(await readFile(new URL("../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json", import.meta.url), "utf8"));
const render = (value) => renderToStaticMarkup(createElement(ApprovalPacket, { packet: value }));
test("UI-07: permitted evidence is visible together; protected facts and actions are not leaked", () => {
  const html = render(packet);
  for (const text of [packet.action.summary, packet.action.target, ...packet.value.derivation.map((part) => part.label), packet.next_step.on_approve, packet.next_step.on_decline]) assert.ok(html.includes(text));
  for (const text of [packet.eligibility.reason_code, packet.eligibility.evidence_set_hash, packet.safety.slot_status, ...packet.safety.risk_signals]) assert.ok(!html.includes(text));
  assert.match(html, /disabled=""[^>]*>Approve/u);
  assert.match(html, /disabled=""[^>]*>Decline/u);
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
});
test("UI-07: invalid, unknown and unsafe packets fail closed", () => {
  for (const bad of [null, {...packet, unexpected: true}, {...packet, action: {...packet.action, summary: "1234\u200e5"}}, {...packet, next_step: {...packet.next_step, on_approve: "internal reason code"}}]) {
    const html = render(bad);
    assert.match(html, /unavailable/iu);
    assert.ok(!html.includes(packet.action.summary));
    assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
  }
});
test("UI-07: tier B and C are displayed as given without claiming an outcome", () => {
  for (const tier of ["B", "C"]) {
    const html = render({...packet, safety: {...packet.safety, connector_tier: tier}});
    assert.match(html, new RegExp(`Tier ${tier}`, "u"));
    assert.doesNotMatch(html, /Verified|Completed/u);
  }
});
