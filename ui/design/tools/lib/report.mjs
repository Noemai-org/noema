import { bare, TYPE } from "./design.mjs";

/**
 * Compares where words are drawn with where the design has them.
 * design: the words of one state. built: [{ t, x, y, w, h }], one entry for each line of text on the page.
 * Returns four lists: missing, extra, moved, and restyled for words in the wrong size or weight.
 */
export function comparePositions(design, built, tolerance = 2) {
  const left = built.map((b) => ({ ...b, key: bare(b.t), used: false })).filter((b) => b.key);
  const missing = [];
  const moved = [];
  const restyled = [];
  for (const item of design) {
    if (!item.t.trim()) continue;
    const step = item.h / item.lines.length;
    item.lines.forEach((line, i) => {
      const key = bare(line);
      if (!key) return;
      const middle = item.y + i * step + step / 2;
      const near = left.filter((b) => !b.used && b.key === key).map((b) => ({ b, d: gap(item, b, middle) })).sort((p, q) => size(p.d) - size(q.d))[0];
      if (!near) { missing.push({ text: line, x: item.x, y: Math.round(middle) }); return; }
      near.b.used = true;
      const want = TYPE[item.style];
      if (want && near.b.size && (Math.abs(near.b.size - want.size) > 0.1 || near.b.weight !== want.weight)) restyled.push({ text: line, is: `${near.b.size}px ${near.b.weight}`, want: `${want.size}px ${want.weight}`, style: item.style });
      if (Math.abs(near.d.x) > tolerance || Math.abs(near.d.y) > tolerance) moved.push({ text: line, right: round(near.d.x), down: round(near.d.y) });
    });
  }
  return { missing, moved, restyled, extra: left.filter((b) => !b.used).map((b) => ({ text: b.t.trim(), x: Math.round(b.x), y: Math.round(b.y) })) };
}

/** Left edges for words set left, right edges for words set right, middles for words set in the middle. */
function gap(item, b, middle) {
  const x = item.al === "r" ? b.x + b.w - (item.x + item.w) : item.al === "c" ? b.x + b.w / 2 - (item.x + item.w / 2) : b.x - item.x;
  return { x, y: b.y + b.h / 2 - middle };
}
const size = (d) => Math.abs(d.x) + Math.abs(d.y);
const round = (n) => Math.round(n * 10) / 10;

export function printPositions({ missing, moved, restyled, extra }) {
  const show = (title, rows, line) => { if (rows.length) console.log(`  ${title}: ${rows.length}\n${rows.slice(0, 30).map((r) => `    ${line(r)}`).join("\n")}${rows.length > 30 ? `\n    and ${rows.length - 30} more` : ""}`); };
  show("In the design, not on the page at that line break", missing, (r) => `"${r.text}" at ${r.x}, ${r.y}`);
  show("On the page, not in the design", extra, (r) => `"${r.text}" at ${r.x}, ${r.y}`);
  show("In the wrong place", moved, (r) => `"${r.text}" is ${Math.abs(r.right)}px too far ${r.right < 0 ? "left" : "right"}, ${Math.abs(r.down)}px too ${r.down < 0 ? "high" : "low"}`);
  show("In the wrong type style", restyled, (r) => `"${r.text}" is ${r.is}, and ${r.style} is ${r.want}`);
}
