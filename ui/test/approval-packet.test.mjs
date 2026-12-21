import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ApprovalPacket } from "../build/js/approval-packet.js";
import { scanVisibleText } from "../build/js/privacy.js";

const packet = JSON.parse(await readFile(new URL("../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json", import.meta.url), "utf8"));
const render = (value) => renderToStaticMarkup(createElement(ApprovalPacket, { packet: JSON.stringify(value) }));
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
test("UI-07: money is rendered exactly, including minor units", () => {
  const p = structuredClone(packet);
  p.value.total.amount_minor = 2000001;
  p.value.derivation[0].part.amount_minor = Number.MAX_SAFE_INTEGER;
  const html = render(p);
  assert.ok(html.includes("NGN 20,000 and 1 kobo"));
  assert.ok(html.includes("NGN 90,071,992,547,409 and 91 kobo"));
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
});
test("UI-07: the customer entry cannot reach the operator packet module", async () => {
  const { dirReader, reach } = await import("./support/module_graph.mjs");
  const { fileURLToPath } = await import("node:url");
  const root = fileURLToPath(new URL("../build/js/", import.meta.url));
  const customer = reach(dirReader(root), ["main.js", "overlay.js", "contract_types/customer.js"]);
  assert.ok(!customer.reached.has("approval-packet.js"));
  assert.ok(!customer.reached.has("contract_types/approval_packet_v1.js"));
  assert.ok(!customer.reached.has("contract_types/operator.js"));
  assert.deepEqual(customer.computed, []);
});
