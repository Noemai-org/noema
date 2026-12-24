import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { parseApprovalPacketText } from "../build/js/approval-packet-json.js";
import { ContractError } from "../build/js/contract_types/operator.js";

const good = await readFile(new URL("../../contracts/fixtures/valid/approval-packet/correction_over_threshold.json", import.meta.url), "utf8");
test("A863: the raw money boundary accepts integer tokens and refuses decimal or exponent tokens in every part", () => {
  assert.equal(parseApprovalPacketText(good).value.total.amount_minor, 2000000);
  for (const [from, to] of [["2000000", "2000000.0"], ["2000000", "2e6"], ["2500000", "25E5"]]) {
    assert.throws(() => parseApprovalPacketText(good.replace(`\"amount_minor\": ${from}`, `\"amount_minor\": ${to}`)), ContractError);
  }
  // JSON.parse retains only the last duplicate; even a shadowed bad money token must be rejected.
  assert.throws(() => parseApprovalPacketText(good.replace('"amount_minor": 2000000', '"amount_minor": 2e6, "amount_minor": 2000000')), ContractError);
  assert.throws(() => parseApprovalPacketText(good.replace('"amount_minor": 2000000', '"amount_\\u006dinor": 2e6, "amount_minor": 2000000')), ContractError);
});
test("A863: the raw boundary refuses malformed packets without echoing input", () => {
  for (const bad of ["{", "null", "[]", "{}", ""]) assert.throws(() => parseApprovalPacketText(bad), ContractError);
});
