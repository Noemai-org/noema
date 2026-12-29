// CON-03 (A2224(b), A2381); REQ-UI-001, REQ-SEC-003, AGENT-15: the operator entry point reads both majors of the clarification. Stored data is immutable, so a reader accepts
// clarification.v1 and clarification.v2; an unknown major is not a parser at all; version 2 holds the shared digit guard, so a label that version 1 let through (five digits of another
// script, ten digits joined by commas) is refused under 2 and still readable under 1. All data is SYNTHETIC.
import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { join } from "node:path";
import { ContractError, PARSERS } from "../build/js/contract_types/operator.js";

const FIXTURES = fileURLToPath(new URL("../../contracts/fixtures/valid/", import.meta.url));
const read = (dir, f) => JSON.parse(readFileSync(join(FIXTURES, dir, f), "utf8"));

test("the operator entry point holds the parser of major 1 and of major 2, and of no other major", () => {
  assert.equal(typeof PARSERS["clarification.v1"], "function");
  assert.equal(typeof PARSERS["clarification.v2"], "function");
  for (const unknown of ["clarification.v0", "clarification.v3", "clarification.v10"]) assert.equal(PARSERS[unknown], undefined, unknown);
});

test("every valid fixture of major 1 and of major 2 parses under its own parser", () => {
  for (const [dir, name] of [["clarification", "clarification.v1"], ["clarification.v2", "clarification.v2"]]) {
    const files = readdirSync(join(FIXTURES, dir)).filter((f) => f.endsWith(".json"));
    assert.ok(files.length >= 6, `${dir} holds its fixtures`);
    for (const f of files) assert.doesNotThrow(() => PARSERS[name](read(dir, f)), `${name}/${f}`);
  }
});

test("a document of major 2 is also a document of major 1 (reading it under either is safe), and refuses unknown members under both", () => {
  const doc = read("clarification.v2", "two_options.json");
  assert.doesNotThrow(() => PARSERS["clarification.v1"](doc));
  for (const name of ["clarification.v1", "clarification.v2"]) assert.throws(() => PARSERS[name]({ ...doc, tenant_id: "ten_a" }), ContractError, name);
});

test("major 2 refuses the digit runs that major 1 let through; major 1 still reads what it stored", () => {
  const base = read("clarification.v2", "two_options.json");
  const label = (text) => ({ ...base, options: [{ option_id: "opt_1", label: text }, base.options[1]] });
  for (const text of ["Account ٢١٤٤٥ today", "Account 12 34-5 today", "Total 1,234,567,890 today"]) {
    assert.throws(() => PARSERS["clarification.v2"](label(text)), ContractError, text);
  }
  assert.doesNotThrow(() => PARSERS["clarification.v1"](label("Account ٢١٤٤٥ today")));
  for (const text of ["NGN 20,000,000 at 07:12", "Account ending 2144", "Total 12,345"]) assert.doesNotThrow(() => PARSERS["clarification.v2"](label(text)), text);
});
