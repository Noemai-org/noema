import test from "node:test";
import { readFile } from "node:fs/promises";
import assert from "node:assert/strict";

// UI-08 folded console (REQ-UI-003; WCAG 2.2 AA; the neutral palette and the one type scale of AGENTS.md section 7): src/tokens.css holds the rules of seven slices that were written apart. A class that two slices
// both declare lets the later one change an earlier screen without anyone reading that screen again (`.console-section`'s margin, `.console-state` turned into a bordered chip), so each selector is declared
// once in its place (at the top level and inside each media query), and the design tokens are one `:root`. SYNTHETIC: no data.

const strip = (css) => css.replace(/\/\*[\s\S]*?\*\//gu, "");

/** The rules of a stylesheet as [context, selector, body]: a rule inside @media or @supports carries that query as its context; a selector list is split. */
function rules(css, context = "") {
  const out = [];
  let i = 0;
  while (i < css.length) {
    const open = css.indexOf("{", i);
    if (open < 0) break;
    const head = css.slice(i, open).trim().replace(/\s+/gu, " ");
    let depth = 1;
    let k = open + 1;
    while (depth > 0 && k < css.length) {
      depth += (css[k] === "{" ? 1 : 0) - (css[k] === "}" ? 1 : 0);
      k += 1;
    }
    const body = css.slice(open + 1, k - 1);
    if (/^@(media|supports)/u.test(head)) out.push(...rules(body, `${context}${head} `));
    else for (const sel of head.split(",")) out.push([context, sel.trim().replace(/\s+/gu, " "), body.trim()]);
    i = k;
  }
  return out;
}

test("no selector is declared twice in the same context, so a later slice cannot override an earlier one", async () => {
  const seen = new Map();
  const twice = [];
  for (const [ctx, sel, body] of rules(strip(await readFile(new URL("../src/tokens.css", import.meta.url), "utf8")))) {
    const key = `${ctx}|${sel}`;
    if (seen.has(key)) twice.push(`${ctx}${sel}: "${seen.get(key).slice(0, 60)}" and "${body.slice(0, 60)}"`);
    else seen.set(key, body);
  }
  assert.deepEqual(twice, [], `declared twice:\n${twice.join("\n")}`);
});

test("the test finds a selector declared twice, in a list too, and tells a media query's own rule from the top level's", () => {
  const css = ".a { color: red; } .b, .a { margin: 0; } @media (max-width: 1px) { .a { color: blue; } }";
  const keys = rules(css).map(([c, s]) => `${c}|${s}`);
  assert.equal(keys.filter((k) => k === "|.a").length, 2);
  assert.equal(keys.filter((k) => k === "@media (max-width: 1px) |.a").length, 1);
});

test("a state chip is only for the states that say no data or no source: the earlier screens' states stay plain words", async () => {
  const css = strip(await readFile(new URL("../src/tokens.css", import.meta.url), "utf8"));
  const state = rules(css).filter(([c, s]) => c === "" && s === ".console-state").map(([, , b]) => b).join(";");
  assert.doesNotMatch(state, /border|padding|display/u, "`.console-state` is on the handoffs, approvals and actions screens: a box drawn round it changes them");
});
