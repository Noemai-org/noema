import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";

// UI-08 (REQ-UI-003; the Architect's rulings of 1 Jan 2027): the customer overlay and its page say Decurrent. A person never reads Noema on a screen.
const FILES = ["src/browser.ts", "src/demo-header.ts", "src/overlay.ts", "src/shell.ts", "index.html"];

test("REQ-UI-003: the overlay, its header, its title and the page title never name Noema", () => {
  for (const f of FILES) {
    const text = readFileSync(new URL(`../${f}`, import.meta.url), "utf8");
    assert.equal(/Noema(?!Resolution)/u.test(text.replace(/parseNoema\w*/gu, "")), false, `${f} names Noema`);
  }
});
