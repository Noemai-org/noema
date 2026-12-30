// Opens a built screen in a real browser, at the size of the design, and says what differs.
//   npm run compare -- console-action--unknown
//   npm run compare -- built
// It writes compare/<state>.png: the design, the built page and the differences, side by side. Look at that picture.
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { chromium } from "@playwright/test";
import { createServer } from "vite";
import { pick, ROOT, wordsOf } from "./lib/design.mjs";
import { comparePictures } from "./lib/pictures.mjs";
import { comparePositions, printPositions } from "./lib/report.mjs";

/** Words may sit this many px from the design, and this share of the picture may clearly differ. */
const NEAR = 2;
const PERCENT = 1.5;

const states = pick(process.argv.slice(2));
const server = await createServer({ root: ROOT, logLevel: "error", server: { port: 0 } });
await server.listen();
const base = server.resolvedUrls.local[0].replace(/\/$/, "");
const browser = await chromium.launch().catch(() => chromium.launch({ channel: "chrome" }));
mkdirSync(join(ROOT, "compare"), { recursive: true });

let wrong = 0;
try {
  for (const state of states) {
    const page = await browser.newPage({ viewport: { width: state.w, height: state.h }, deviceScaleFactor: 1, reducedMotion: "reduce" });
    const problems = [];
    page.on("pageerror", (error) => problems.push(error.message));
    page.on("console", (message) => { if (message.type() === "error") problems.push(message.text()); });

    await page.goto(base + state.url, { waitUntil: "networkidle" });
    await loadFonts(page);
    const built = await page.screenshot({ fullPage: true, animations: "disabled", caret: "hide" });
    const lines = await page.evaluate(linesOfText);

    const svg = readFileSync(join(ROOT, `design/screens/${state.id}.svg`), "utf8").replace(/<metadata>[\s\S]*?<\/metadata>/g, "");
    await page.setContent(`<link rel="stylesheet" href="${base}/src/styles/type.css?direct"><style>body{margin:0}svg{display:block}</style>${svg}`, { waitUntil: "networkidle" });
    await loadFonts(page);
    const design = await page.screenshot({ clip: { x: 0, y: 0, width: state.w, height: state.h }, animations: "disabled" });
    await page.close();

    const positions = comparePositions(wordsOf(state.id), lines, NEAR);
    const picture = comparePictures(design, built);
    writeFileSync(join(ROOT, "compare", `${state.id}.png`), picture.sheet);
    const bad = positions.missing.length + positions.extra.length + positions.moved.length + positions.restyled.length > 0 || picture.percent > PERCENT || Math.abs(picture.taller) > NEAR || problems.length > 0;
    if (bad) wrong += 1;
    console.log(`${bad ? "WRONG" : "ok   "} ${state.id}  ${picture.percent.toFixed(2)}% of the picture differs${picture.taller ? `, ${Math.abs(picture.taller)}px ${picture.taller > 0 ? "taller" : "shorter"} than the design` : ""}`);
    printPositions(positions);
    for (const problem of problems) console.log(`  the browser said: ${problem}`);
  }
} finally {
  await browser.close();
  await server.close();
}
console.log(`\nThe pictures are in compare/.${wrong ? ` ${wrong} to fix.` : ""}`);
process.exit(wrong ? 1 : 0);

function loadFonts(page) {
  return page.evaluate(async () => { await Promise.all([...document.fonts].map((font) => font.load())); await document.fonts.ready; });
}

/** Runs in the page: every line of text a person can see, with its place. Words for screen readers only are left out. */
function linesOfText() {
  const lines = [];
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (walker.nextNode()) {
    const node = walker.currentNode;
    const parent = node.parentElement;
    if (!node.data.trim() || !parent || parent.closest(".visually-hidden, script, style, title, option, textarea") || !parent.checkVisibility()) continue;
    const style = getComputedStyle(parent);
    const look = { size: parseFloat(style.fontSize), weight: Number(style.fontWeight) };
    let line = null;
    for (const word of node.data.matchAll(/\S+/g)) {
      const range = document.createRange();
      range.setStart(node, word.index);
      range.setEnd(node, word.index + word[0].length);
      const box = range.getBoundingClientRect();
      if (!box.width) continue;
      const top = box.top + scrollY;
      if (line && Math.abs(line.y - top) < box.height / 2) { line.t += ` ${word[0]}`; line.w = box.right - line.x; } else { line = { t: word[0], x: box.left, y: top, w: box.width, h: box.height, ...(node.parentElement.closest("svg") ? {} : look) }; lines.push(line); }
    }
  }
  for (const field of document.querySelectorAll("input, textarea, select")) {
    if (["radio", "checkbox", "hidden"].includes(field.type) || !field.checkVisibility()) continue;
    const words = field.tagName === "SELECT" ? field.selectedOptions[0]?.text : field.value || field.placeholder;
    if (!words) continue;
    const box = field.getBoundingClientRect();
    const style = getComputedStyle(field);
    const x = box.left + parseFloat(style.paddingLeft) + parseFloat(style.borderLeftWidth);
    const tall = field.tagName === "TEXTAREA";
    lines.push({ t: words, x, y: tall ? box.top + scrollY + parseFloat(style.paddingTop) : box.top + scrollY, w: 0, size: parseFloat(style.fontSize), weight: Number(style.fontWeight), h: tall ? parseFloat(style.lineHeight) : box.height });
  }
  return lines;
}
