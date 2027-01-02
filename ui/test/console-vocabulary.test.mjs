import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";

// The Architect's rulings of 1 Jan 2027, item 10: the product name on a console screen is Decurrent; the old name is the repository's and is on no screen. Every string literal of ui/console/src is held to that; a
// wire identifier (a header name) is code and may carry it, never a sentence. Written before the fix and seen failing against the sources as they were (shell.ts:47 and :136, actions.ts:49, :92 and :95, and more).
const DIR = new URL("../console/src/", import.meta.url);
const LITERAL = /"((?:[^"\\\n]|\\.)*)"|`((?:[^`\\]|\\.)*)`/gu;
const OLD = new RegExp("noe" + "ma", "iu");

test("no string of the console screens says the old name", () => {
  const found = [];
  for (const f of readdirSync(DIR).filter((n) => n.endsWith(".ts"))) {
    const src = readFileSync(new URL(f, DIR), "utf8").replace(/\/\*[\s\S]*?\*\/|(^|[^:])\/\/.*$/gmu, "$1");
    for (const m of src.matchAll(LITERAL)) {
      const s = m[1] ?? m[2];
      if (OLD.test(s) && !/^X-[A-Za-z]+-[A-Za-z-]+$/u.test(s)) found.push(`${f}: ${s.slice(0, 70)}`);
    }
  }
  assert.deepEqual(found, []);
});

// R24 (the Architect's rulings of 1 Jan 2027): SYNTHETIC is on no product screen and the support-desk word Resolution is on none either. Field names and CSS classes are code; a string that a person reads is the test.
const BANNED = [/SYNTHETIC/u, /\bsynthetic\b.* |.* \bsynthetic\b/iu, /\bresolutions?\b/iu];
const SCREEN_FILES = ["console/src/", "src/"];

test("no string of a console or overlay screen says SYNTHETIC or Resolution", () => {
  const found = [];
  for (const dir of SCREEN_FILES) {
    const base = new URL(`../${dir}`, import.meta.url);
    for (const f of readdirSync(base).filter((n) => n.endsWith(".ts") && !n.includes("contract_types"))) {
      const src = readFileSync(new URL(f, base), "utf8").replace(/\/\*[\s\S]*?\*\/|(^|[^:])\/\/.*$/gmu, "$1");
      for (const m of src.matchAll(LITERAL)) {
        const s = m[1] ?? m[2];
        if ((/^[a-z][A-Za-z0-9_-]*$/u.test(s) || /^[A-Z][A-Z0-9_]*$/u.test(s)) && !/SYNTHETIC/u.test(s)) continue; // one word of code: a field, a class, a key, an enum name
        if (BANNED.some((re) => re.test(s))) found.push(`${dir}${f}: ${s.slice(0, 70)}`);
      }
    }
  }
  assert.deepEqual(found, []);
});
