// Puts changed words on every page of the design.
//   1. Change a sentence in design/copy/<surface>.json. Leave its key as it is.
//   2. npm run copy
// Every page that uses the sentence gets the new one. `npm run copy -- --check` only says which pages are behind.
import { existsSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { ROOT, SCREENS } from "./lib/design.mjs";

const check = process.argv.includes("--check");
const esc = (t) => t.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
const flat = (t) => t.replace(/<br[^>]*>|<\/tspan><tspan[^>]*>/g, " ").replace(/\s+/g, " ").trim();
let behind = 0;
const byHand = [];
const LAST = join(ROOT, "design/pages/last.json");
if (!existsSync(LAST)) remember();
const last = Object.fromEntries(Object.entries(JSON.parse(readFileSync(LAST, "utf8"))).map(([surface, sections]) => [surface, flatten(sections)]));
for (const screen of SCREENS) {
  const copy = JSON.parse(readFileSync(join(ROOT, `design/copy/${screen.surface}.json`), "utf8"));
  const read = (key) => { const at = key.indexOf("."); const words = copy[key.slice(0, at)]?.[key.slice(at + 1)]; if (words === undefined) throw new Error(`design/copy/${screen.surface}.json has no ${key}`); return words; };
  for (const state of screen.states) {
    const file = join(ROOT, `design/pages/${state.id}.html`);
    const words = JSON.parse(readFileSync(join(ROOT, `design/words/${state.id}.json`), "utf8"));
    const was = last[screen.surface] ?? {};
    let page = readFileSync(file, "utf8");
    const before = page;
    for (const key of new Set([words.title, ...words.words.split(" "), ...(words.labels?.split(" ") ?? [])])) {
      const old = was[key], now = read(key);
      if (old === undefined || old === now) continue;
      page = page
        .replace(/>((?:[^<]|<br[^>]*>|<\/tspan><tspan[^>]*>)+)</g, (all, text) => { if (flat(text) !== esc(old)) return all; if (/<tspan/.test(text)) { byHand.push(`${state.id}: “${old}”`); return all; } const [, before, after] = text.match(/^(\s*)[\s\S]*?(\s*)$/); return `>${before}${esc(now)}${after}<`; })
        .replace(/ (data-label|aria-label|placeholder|value|title|alt)="([^"]*)"/g, (all, name, text) => (text === esc(old).replace(/"/g, "&quot;") ? ` ${name}="${esc(now).replace(/"/g, "&quot;")}"` : all))
        .replace(/<title>([^<]*)<\/title>/, (all, text) => (key === words.title ? all.replace(esc(old), esc(now)) : all));
    }
    if (page === before) continue;
    behind += 1;
    console.log(`${check ? "behind" : "changed"}  ${state.id}`);
    if (!check) writeFileSync(file, page);
  }
}
if (byHand.length) console.log(`\nThese are on several lines inside a drawing. Set the lines by hand in design/pages, or a word will stick out:\n${byHand.map((line) => `  ${line}`).join("\n")}`);
if (!check) remember();
console.log(behind ? `\n${behind} pages ${check ? "still have the old words. Run npm run copy." : "have the new words. Run npm run fit to see that they still fit."}` : "Every page has the words in design/copy.");
process.exit(check && behind ? 1 : 0);

/** design/pages/last.json holds the words as they are on the pages now, laid out like design/copy, so the next change can be found. */
function remember() {
  const all = {};
  for (const name of readdirSync(join(ROOT, "design/copy")).filter((f) => f.endsWith(".json")).sort()) all[name.slice(0, -5)] = JSON.parse(readFileSync(join(ROOT, "design/copy", name), "utf8"));
  writeFileSync(LAST, `${JSON.stringify(all, null, 2)}\n`);
}

/** {"section": {"key": "words"}} as {"section.key": "words"}, the way a page names them. */
function flatten(sections) {
  return Object.fromEntries(Object.entries(sections).flatMap(([section, words]) => Object.entries(words).map(([key, text]) => [`${section}.${key}`, text])));
}
