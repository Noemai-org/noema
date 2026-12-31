// Opens every page of the design in a real browser at six widths and says what doesn't fit.
//   npm run fit                     every page
//   npm run fit -- console-home     one screen, with all its states
//   npm run fit -- --pictures pics  also saves a picture of each page at four widths
//   npm run fit -- --built          the same checks on the built screens, for everything in design/built.json
import { existsSync, mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";
import { chromium } from "@playwright/test";

const ROOT = fileURLToPath(new URL("..", import.meta.url));
const WIDTHS = [360, 390, 820, 1280, 1440, 1920];
const HEIGHTS = { 360: 740, 390: 844, 820: 1180, 1280: 800, 1440: 900, 1920: 1080 };
const PICTURED = [390, 820, 1440, 1920];
const TYPES = { ".html": "text/html", ".css": "text/css", ".svg": "image/svg+xml", ".woff2": "font/woff2", ".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp", ".json": "application/json", ".js": "text/javascript" };

const args = process.argv.slice(2);
const at = args.indexOf("--pictures");
const out = at >= 0 ? args.splice(at, 2)[1] ?? "fit" : null;
const built = args.includes("--built");
const only = args.filter((arg) => !arg.startsWith("--"));

let base, stop, pages;
if (built) {
  const { createServer: vite } = await import("vite");
  const server = await vite({ root: ROOT, logLevel: "error", server: { port: 0 } });
  await server.listen();
  base = server.resolvedUrls.local[0].replace(/\/$/, "");
  stop = () => server.close();
  const done = new Set(JSON.parse(readFileSync(join(ROOT, "design/built.json"), "utf8")));
  pages = JSON.parse(readFileSync(join(ROOT, "design/routes.json"), "utf8")).screens.filter((s) => done.has(s.screen)).flatMap((s) => s.states.map((state) => ({ id: state.id, url: state.url })));
} else {
  const server = createServer((request, response) => {
    const asked = normalize(decodeURIComponent(new URL(request.url, "http://x").pathname));
    const path = [join(ROOT, asked), join(ROOT, "public", asked)].find((p) => p.startsWith(ROOT) && existsSync(p));
    if (!path) return response.writeHead(404).end();
    response.writeHead(200, { "content-type": TYPES[extname(path)] ?? "application/octet-stream" }).end(readFileSync(path));
  });
  await new Promise((ready) => server.listen(0, "127.0.0.1", ready));
  base = `http://127.0.0.1:${server.address().port}`;
  stop = () => server.close();
  pages = readdirSync(join(ROOT, "design/pages")).filter((f) => f.endsWith(".html")).map((f) => ({ id: f.slice(0, -5), url: `/design/pages/${f}` }));
}
if (only.length) pages = pages.filter(({ id }) => only.some((name) => id === name || id.startsWith(`${name}--`)));

const browser = await chromium.launch().catch(() => chromium.launch({ channel: "chrome" }));
if (out) mkdirSync(join(ROOT, out), { recursive: true });
const found = [];
const work = [...pages];
async function worker() {
  const page = await browser.newPage({ reducedMotion: "reduce" });
  let missing = [];
  page.on("response", (r) => { if (r.status() >= 400) missing.push(`missing file ${new URL(r.url()).pathname}`); });
  page.on("pageerror", (error) => missing.push(error.message));
  for (let next; (next = work.shift()); ) {
    missing = [];
    await page.goto(base + next.url, { waitUntil: "load" });
    for (const width of WIDTHS) {
      await page.setViewportSize({ width, height: HEIGHTS[width] });
      await page.evaluate(() => Promise.all([...document.fonts].map((f) => f.load().catch(() => {}))).then(() => document.fonts.ready));
      for (const problem of [...missing, ...(await page.evaluate(look, width))]) found.push({ page: next.id, width, problem });
      missing = [];
      if (out && PICTURED.includes(width)) await page.screenshot({ path: join(ROOT, out, `${next.id}.${width}.jpg`), type: "jpeg", quality: 60, fullPage: true });
    }
  }
  await page.close();
}
await Promise.all(Array.from({ length: 4 }, worker));
await browser.close();
await stop();

found.sort((a, b) => a.page.localeCompare(b.page) || a.width - b.width);
const lines = new Map();
for (const { page, width, problem } of found) {
  const key = `${page}  ${problem}`;
  lines.set(key, [...(lines.get(key) ?? []), width]);
}
for (const [line, widths] of lines) console.log(`${line}  [${widths.join(", ")}]`);
if (out) writeFileSync(join(ROOT, out, "report.json"), JSON.stringify(found, null, 1));
console.log(`\n${pages.length} pages at ${WIDTHS.length} widths. ${found.length ? `${new Set(found.map((f) => f.page)).size} pages need a look.` : "Everything fits."}`);
process.exit(found.length || !pages.length ? 1 : 0);

/** Runs inside the page. */
function look(width) {
  const said = [];
  const say = (what) => { if (said.length < 12 && !said.includes(what)) said.push(what); };
  const doc = document.documentElement;
  const name = (el) => `“${(el.innerText || el.getAttribute("aria-label") || el.className || el.tagName).toString().trim().replace(/\s+/g, " ").slice(0, 46)}”`;
  const seen = (el) => { const b = el.getBoundingClientRect(); const s = getComputedStyle(el); return b.width > 1 && b.height > 1 && s.visibility !== "hidden" && s.opacity !== "0" && el.checkVisibility(); };
  const scrolls = (el) => { for (let p = el.parentElement; p; p = p.parentElement) if (/(auto|scroll)/.test(getComputedStyle(p).overflowX) && p.scrollWidth > p.clientWidth) return true; return false; };

  if (doc.scrollWidth > width + 1) say(`scrolls sideways by ${doc.scrollWidth - width}px`);

  // Nothing leaves the page, and no text is cut off or lies on other text
  const texts = [];
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node; (node = walk.nextNode()); ) {
    if (!node.data.trim()) continue;
    const el = node.parentElement;
    if (!seen(el) || el.closest(".visually-hidden,svg,option")) continue;
    const range = document.createRange(); range.selectNodeContents(node);
    const boxes = [...range.getClientRects()].filter((b) => b.width > 1);
    if (!boxes.length) continue;
    const left = Math.min(...boxes.map((b) => b.left)), right = Math.max(...boxes.map((b) => b.right));
    if ((right > width + 1 || left < -1) && !scrolls(el)) say(`leaves the page: ${name(el)}`);
    if (parseFloat(getComputedStyle(el).fontSize) < 11.5) say(`text under 12px: ${name(el)}`);
    for (let p = el; p && p !== document.body; p = p.parentElement) {
      const s = getComputedStyle(p);
      if (s.overflowX === "hidden" || s.overflowX === "clip") { const b = p.getBoundingClientRect(); if (right > b.right + 1.5 && s.textOverflow !== "ellipsis") { say(`cut off: ${name(el)}`); } break; }
      if (/(auto|scroll)/.test(s.overflowX)) break;
    }
    const lead = parseFloat(getComputedStyle(el).lineHeight) || 0;
    texts.push({ el, boxes: boxes.map((b) => { const over = Math.max(0, (b.height - lead) / 2); return { left: b.left, right: b.right, top: b.top + (lead ? over : 0), bottom: b.bottom - (lead ? over : 0) }; }) });
  }
  for (const el of document.querySelectorAll("svg text")) { if (!seen(el)) continue; const b = el.getBoundingClientRect(); if (b.right > width + 1 || b.left < -1) say(`drawing leaves the page: “${el.textContent.slice(0, 40)}”`); const scale = b.height / (el.getBBox().height || b.height); if (parseFloat(getComputedStyle(el).fontSize) * scale < 10) say(`drawing text too small: “${el.textContent.slice(0, 40)}”`); }
  const over = document.querySelector(".over");
  const flat = texts.filter(({ el }) => !over || over.contains(el)).filter(({ el }) => !el.closest(".topbar,.bottom,.top,.site,.contents,.docs-nav")).flatMap(({ el, boxes }) => boxes.map((b) => ({ el, b }))).sort((a, b) => a.b.top - b.b.top);
  for (let i = 0; i < flat.length; i++) for (let j = i + 1; j < flat.length && flat[j].b.top < flat[i].b.bottom - 4; j++) {
    const a = flat[i], c = flat[j];
    if (a.el === c.el || a.el.contains(c.el) || c.el.contains(a.el)) continue;
    const x = Math.min(a.b.right, c.b.right) - Math.max(a.b.left, c.b.left), y = Math.min(a.b.bottom, c.b.bottom) - Math.max(a.b.top, c.b.top);
    if (x > 3 && y > 5) say(`overlap: ${name(a.el)} and ${name(c.el)}`);
  }

  // Words that touch the words or the button beside them
  const block = (el) => el.closest("p,h1,h2,h3,h4,dt,dd,button,a.btn,label,.code,pre,.row > *,.col > *,td,th,li");
  for (let i = 0; i < flat.length; i++) for (let j = i + 1; j < flat.length && flat[j].b.top < flat[i].b.bottom - 4; j++) {
    const a = flat[i], c = flat[j]; if (block(a.el) === block(c.el) || a.el.closest(".code,pre,[class*=mono]") || c.el.closest(".code,pre,[class*=mono]")) continue;
    const between = Math.max(a.b.left, c.b.left) - Math.min(a.b.right, c.b.right);
    if (between >= -3 && between < 3.5) say(`touching: ${name(a.el)} and ${name(c.el)}`);
  }
  for (const el of document.querySelectorAll(".btn")) { if (!seen(el) || (over && !over.contains(el)) || el.closest(".topbar,.top,.site,.bottom")) continue; const b = el.getBoundingClientRect(); const over_ = flat.find(({ el: t, b: q }) => !el.contains(t) && !t.closest(".btn") && q.right > b.left + 4 && q.left < b.right - 4 && b.top - q.bottom < 4 && b.top - q.bottom > -4); if (over_) say(`button against the words above it: ${name(el)}`); }

  // No screenful of nothing between two things
  const blocks = [...document.querySelectorAll("p,h1,h2,h3,h4,li,td,th,dt,dd,button,a,input,img,svg,summary,label,span,.art,.pic,hr")].filter((el) => seen(el) && !el.closest(".sidebar,.docs-nav,.over") && !el.classList.contains("bottom")).map((el) => { const b = el.getBoundingClientRect(); return [b.top + scrollY, b.bottom + scrollY]; }).sort((a, b) => a[0] - b[0]);
  let reached = 0;
  for (const [top, bottom] of blocks) { if (reached && top - reached > (width < 1100 ? 260 : 320)) { say(`an empty gap of ${Math.round(top - reached)}px, ${Math.round(reached)}px down`); break; } reached = Math.max(reached, bottom); }

  for (const el of document.querySelectorAll(".cols-box,.tbl-box")) if (el.checkVisibility() && el.getBoundingClientRect().width < Math.min(200, width / 2)) say(`squeezed to ${Math.round(el.getBoundingClientRect().width)}px: ${name(el)}`);

  // Big enough to press with a thumb
  if (width < 1100) for (const el of document.querySelectorAll("button,a,input,select,textarea,summary")) {
    if (!seen(el) || (el.closest("p,.foot,td") && !el.classList.contains("btn"))) continue;
    const b = el.getBoundingClientRect();
    if (b.height < 24 || b.width < 24) say(`hard to press, ${Math.round(b.width)} by ${Math.round(b.height)}: ${name(el)}`);
    else if (el.classList.contains("btn") && b.height < 43.5) say(`button under 44px: ${name(el)}`);
  }

  // The brand, the stop and the main action
  if (![...document.querySelectorAll("img")].some((img) => /decurrent-logo/.test(img.src) && seen(img) && img.getBoundingClientRect().width > 60)) say("no Decurrent logo in view");
  if (!document.title.includes("Decurrent")) say("no Decurrent in the page title");
  for (const img of document.querySelectorAll("img")) if (img.complete && !img.naturalWidth) say(`picture didn't load: ${img.getAttribute("src")}`);
  if (document.querySelector(".topbar")) {
    const s = document.querySelector(".topbar .stop"), b = s?.getBoundingClientRect();
    if (!b || b.width < 40 || b.right > width || b.left < 0 || b.bottom > innerHeight) say("the stop isn't in view");
    if (width < 1100 && !seen(document.querySelector(".topbar .menu summary"))) say("no menu button");
  }
  for (const bar of document.querySelectorAll(".bottom")) { if (!seen(bar)) continue; const b = bar.getBoundingClientRect(); if (width < 700 && b.bottom > innerHeight + 2 && getComputedStyle(bar).position === "sticky" && bar.parentElement.getBoundingClientRect().top < innerHeight - 160) say("the main action isn't within reach"); if (b.right > width + 1) say("the main action leaves the page"); }
  return said;
}
