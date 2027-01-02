// Checks every word on a screen against the design, with no browser.
//   npm run words -- console-action
// It catches missing words, invented words and changed words. It says nothing about how a screen looks.
import { render } from "../.static/entry-static.js";
import { bare, pick, wordsOf } from "./lib/design.mjs";

const ENTITIES = { amp: "&", lt: "<", gt: ">", quot: '"', "#x27": "'", "#39": "'" };
const decode = (text) => text.replace(/&(amp|lt|gt|quot|#x27|#39);/g, (_, name) => ENTITIES[name]);

/** The text a person sees. Words only for screen readers are left out, and so is a second copy that shows at another width (`data-again`), because the design counts neither. */
function visibleTexts(html) {
  const texts = [];
  const hidden = [];
  let depth = 0;
  for (const [, tag, text] of html.matchAll(/(<[^>]*>)|([^<]+)/g)) {
    if (tag) {
      if (tag.startsWith("</")) { depth -= 1; if (hidden.at(-1) === depth) hidden.pop(); continue; }
      const field = tag.match(/^<(?:input|textarea)[^>]*?(?:\svalue|\splaceholder)="([^"]+)"/);
      if (field && !hidden.length && !/type="(radio|checkbox|hidden)"/.test(tag)) texts.push(decode(field[1]));
      if (tag.endsWith("/>") || /^<(input|img|br|hr|col|meta|link)\b/.test(tag)) continue;
      if (/class="[^"]*visually-hidden|\sdata-again\b|\saria-hidden="true"/.test(tag)) hidden.push(depth);
      depth += 1;
    } else if (!hidden.length && text.trim()) texts.push(decode(text));
  }
  return texts;
}

let wrong = 0;
for (const state of pick(process.argv.slice(2))) {
  const design = wordsOf(state.id);
  const built = visibleTexts(render(state.url));
  const page = bare(built.join(""));
  const known = design.map(bare);
  const all = known.join("|");
  const missing = [...new Set(design)].filter((t) => !page.includes(bare(t)));
  const invented = [...new Set(built)].filter((t) => bare(t) && !all.includes(bare(t)));
  const short = missing.length ? [] : countShort(design, built);
  // Same letters in all? This catches a word shown once too often, which the lists above can't see.
  const over = missing.length || invented.length || short.length ? 0 : page.length - known.join("").length;
  const ok = !over && !missing.length && !invented.length && !short.length;
  if (!ok) wrong += 1;
  console.log(`${ok ? "ok   " : "WRONG"} ${state.id}`);
  for (const t of missing) console.log(`  missing:  ${JSON.stringify(t)}`);
  for (const t of invented) console.log(`  invented: ${JSON.stringify(t.trim())}`);
  if (over) console.log(`  ${Math.abs(over)} letters too ${over > 0 ? "many" : "few"}: ${over > 0 ? "something is on the page more often than in the design" : "something is on the page less often than in the design"}`);
  for (const t of short) console.log(`  shown fewer times than in the design: ${JSON.stringify(t)}`);
}
if (wrong) { console.log(`\n${wrong} to fix.`); process.exit(1); }

function countShort(design, built) {
  const count = (list) => list.reduce((map, t) => map.set(bare(t), (map.get(bare(t)) ?? 0) + 1), new Map());
  const need = count(design);
  const have = count(built);
  return [...new Set(design)].filter((t) => have.has(bare(t)) && have.get(bare(t)) < need.get(bare(t)));
}
