import test from "node:test";
import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import { parseVerifiedResolution } from "../build/js/verified.js";

const load = async (name, dir = "noema-resolution.v2") => JSON.parse(await readFile(new URL(`../../contracts/fixtures/valid/${dir}/${name}.json`, import.meta.url), "utf8"));

test("REQ-UI-001: verified requires a nonempty set of achieved verdicts", async () => {
  const good = await load("verified_scenario_opened");
  assert.equal(parseVerifiedResolution(good).verified, true);
  assert.throws(() => parseVerifiedResolution({ ...good, verified: false }));
  const none = await load("unverified_no_verdicts");
  assert.equal(parseVerifiedResolution(none).verified, false);
  assert.throws(() => parseVerifiedResolution({ ...none, verified: true }));
  const mixed = await load("mixed_verdicts_unverified");
  assert.throws(() => parseVerifiedResolution({ ...mixed, verified: true }));
  assert.equal(parseVerifiedResolution(mixed).verified, false);
});

// CON-03 (A2224(b), A2381; REQ-API-001, AGENT-15): the page reads noema-resolution.v2 and only that. A message of major 1 (the old member names), a major the contract does not have, and a v2 message
// that still carries an old member name are refused, so a message of one major is never taken for another.
test("REQ-API-001: a message of another major, or with an old member name, is refused", async () => {
  const v1 = await load("verified_case_opened", "noema-resolution");
  assert.throws(() => parseVerifiedResolution(v1));
  const good = await load("verified_scenario_opened");
  for (const major of ["1.0", "3.0", "2", "x"]) assert.throws(() => parseVerifiedResolution({ ...good, schema_version: major }), undefined, major);
  const { scenario_ref, owner_group, end_user_message, ...rest } = good;
  for (const old of [{ case_ref: scenario_ref }, { owner_queue: owner_group }, { customer_message: end_user_message }]) {
    assert.throws(() => parseVerifiedResolution({ ...good, ...old }));
  }
  assert.throws(() => parseVerifiedResolution({ ...rest, scenario_ref, owner_group, customer_message: end_user_message }));
});

test("REQ-SEC-003: the end-user message holds the shared digit guard", async () => {
  const good = await load("verified_scenario_opened");
  for (const text of ["call 12345 now", "call 1234 5678 90", "٠١٢٣٤ now", "1,234,567,890"]) {
    assert.throws(() => parseVerifiedResolution({ ...good, end_user_message: text }), undefined, text);
  }
});
