import { bare } from "./design.mjs";

/**
 * Compares where words are on the built page with where the design has them, at the same width.
 * Both are lists of [{ t, x, y, w, h, size, weight }], one entry for each line of text.
 * Returns four lists: missing, extra, moved, and restyled for words in the wrong size or weight.
 */
export function comparePositions(design, built, tolerance = 2) {
  const left = built.map((b) => ({ ...b, key: bare(b.t), used: false })).filter((b) => b.key);
  const missing = [];
  const moved = [];
  const restyled = [];
  for (const item of design) {
    const key = bare(item.t);
    if (!key) continue;
    const near = left.filter((b) => !b.used && b.key === key).map((b) => ({ b, d: { x: b.x - item.x, y: b.y + b.h / 2 - (item.y + item.h / 2) } })).sort((p, q) => size(p.d) - size(q.d))[0];
    if (!near) { missing.push({ text: item.t, x: Math.round(item.x), y: Math.round(item.y) }); continue; }
    near.b.used = true;
    if (item.size && near.b.size && (Math.abs(near.b.size - item.size) > 0.1 || near.b.weight !== item.weight)) restyled.push({ text: item.t, is: `${near.b.size}px ${near.b.weight}`, want: `${item.size}px ${item.weight}` });
    if (Math.abs(near.d.x) > tolerance || Math.abs(near.d.y) > tolerance) moved.push({ text: item.t, right: round(near.d.x), down: round(near.d.y) });
  }
  return { missing, moved, restyled, extra: left.filter((b) => !b.used).map((b) => ({ text: b.t.trim(), x: Math.round(b.x), y: Math.round(b.y) })) };
}

const size = (d) => Math.abs(d.x) + Math.abs(d.y);
const round = (n) => Math.round(n * 10) / 10;

export function printPositions({ missing, moved, restyled, extra }) {
  const show = (title, rows, line) => { if (rows.length) console.log(`  ${title}: ${rows.length}\n${rows.slice(0, 30).map((r) => `    ${line(r)}`).join("\n")}${rows.length > 30 ? `\n    and ${rows.length - 30} more` : ""}`); };
  show("In the design, not on the page at that line break", missing, (r) => `"${r.text}" at ${r.x}, ${r.y}`);
  show("On the page, not in the design", extra, (r) => `"${r.text}" at ${r.x}, ${r.y}`);
  show("In the wrong place", moved, (r) => `"${r.text}" is ${Math.abs(r.right)}px too far ${r.right < 0 ? "left" : "right"}, ${Math.abs(r.down)}px too ${r.down < 0 ? "high" : "low"}`);
  show("In the wrong type style", restyled, (r) => `"${r.text}" is ${r.is}, and the design has ${r.want}`);
}
