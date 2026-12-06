import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { ApprovalPacketView } from "../build/js/approval-packet-view.js";
import { parseApprovalPacketViewText } from "../build/js/approval-packet-json.js";
import { scanVisibleText } from "../build/js/privacy.js";
const raw = await readFile(new URL("../../contracts/fixtures/valid/approval-packet-view/full_with_delegation.json", import.meta.url), "utf8");
const packet = JSON.parse(raw);
const render = (value) => renderToStaticMarkup(createElement(ApprovalPacketView, { packet: value }));
test("A900: the view displays backend labels and complete permitted evidence without internal codes", () => {
  const html = render(raw);
  for (const text of [packet.action.summary, packet.action.target, packet.action.capability.label, packet.eligibility.reason.label, packet.safety.slot_status.label, packet.safety.connector_tier.label, packet.safety.risk_signals[0].label, packet.safety.delegation.actor_kind.label, packet.next_step.on_approve, packet.next_step.on_decline]) assert.ok(html.includes(text), `missing ${text}`);
  for (const text of [packet.packet_hash, packet.eligibility.reason.code, packet.safety.slot_status.code, packet.safety.risk_signals[0].code, packet.safety.delegation.delegation_id]) assert.ok(!html.includes(text));
  assert.match(html, /disabled=""[^>]*>Approve/u); assert.match(html, /disabled=""[^>]*>Decline/u);
  assert.deepEqual(scanVisibleText(html.replace(/<[^>]*>/gu, " ")), []);
});
test("A900: view money is validated before numeric lexical form is lost", () => {
  assert.ok(parseApprovalPacketViewText(raw));
  for (const token of ["2000000.0", "2e6", "2E6"]) assert.throws(() => parseApprovalPacketViewText(raw.replace('"amount_minor": 2000000', `"amount_minor": ${token}`)));
});
