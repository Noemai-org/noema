import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// UI-08 (the Architect's ruling of 31 Dec 2026, items 6 and 18): the product name on a screen is Decurrent; "Noema" is the repository's name and appears on no screen. A wire identifier (a header name)
// may carry it in code, never in a sentence a person reads. This reads the source of the held-action screen (`labels.ts`, `held.ts`, `held-view.ts`) and refuses the old name in every string literal that is
// not a wire identifier. Every sentence the screen shows lives in labels.ts by key (the copy file), so that a re-skin changes no behaviour.
const FILES = ["labels.ts", "held.ts", "held-view.ts"];
const LITERAL = /"((?:[^"\\\n]|\\.)*)"|`((?:[^`\\]|\\.)*)`/gu;
const KEYS = new Set(["Escape", "Tab", "Enter"]); // key names of the keyboard, not words
const WIRE = /^(?:X-Noema-[A-Za-z-]+)$/u;

const sourceOf = (f) => readFileSync(new URL(`../console/src/${f}`, import.meta.url), "utf8").replace(/\/\*[\s\S]*?\*\/|(^|[^:])\/\/.*$/gmu, "$1");

test("no screen string of the held action says the old name", () => {
  const found = [];
  for (const f of FILES) for (const m of sourceOf(f).matchAll(LITERAL)) {
    const s = m[1] ?? m[2];
    if (/noema/iu.test(s) && !WIRE.test(s) && !/^(\.\/|\.\.\/)/u.test(s)) found.push(`${f}: ${s.slice(0, 80)}`);
  }
  assert.deepEqual(found, []);
});

test("held-view.ts holds no sentence of its own: every word comes from labels.ts by key", () => {
  const found = [];
  for (const m of sourceOf("held-view.ts").matchAll(LITERAL)) {
    const s = m[1] ?? m[2];
    // a word a person reads starts with a capital and has lower-case letters; a class name, a selector, an id, an event key and an import path do not
    if (/^[A-Z]/u.test(s.trim()) && /[a-z]/u.test(s) && !KEYS.has(s)) found.push(s.slice(0, 80));
  }
  assert.deepEqual(found, []);
});
