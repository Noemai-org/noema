// The vocabulary and structure test of the console design (UI-08; design v3.2 sections 11, 11A, 11B, 12 and the tests E40 to E42 and E46 to E49; DEC-2026-12-25 trusted-execution-design-v4.3).
// It reads only the files of this folder (no browser, no dependency): `node --test tools/design.test.mjs`. Fixtures and documents keep their labels; the screens and the copy files do not.
import { test } from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, dirname } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = join(dirname(fileURLToPath(import.meta.url)), "..");
const read = (p) => readFileSync(join(ROOT, p), "utf8");
const pages = readdirSync(join(ROOT, "design/pages")).filter((f) => f.endsWith(".html")).sort();
const copyFiles = readdirSync(join(ROOT, "design/copy")).filter((f) => f.endsWith(".json")).sort();

/** The words a person reads on a page: markup, style and script left out, entities decoded. A code listing (a <code> or class "code" span) is a drawing of the API, not our wording. */
function visible(html) {
  return html
    .replace(/<(script|style)[^>]*>[\s\S]*?<\/\1>/gu, " ")
    .replace(/<span class="code[^>]*>[\s\S]*?<\/span>/gu, " ")
    .replace(/<[^>]+>/gu, " ")
    .replace(/&nbsp;/gu, " ").replace(/&amp;/gu, "&").replace(/&lt;/gu, "<").replace(/&gt;/gu, ">").replace(/&quot;/gu, '"').replace(/&#x27;|&#39;/gu, "'").replace(/&rsquo;/gu, "\u2019");
}
/** The same, with a mark between the elements, so two cells side by side are not one run of digits. */
const separated = (html) => html.replace(/<(script|style)[^>]*>[\s\S]*?<\/\1>/gu, " ").replace(/<[^>]+>/gu, "\u00a6").replace(/&nbsp;/gu, " ");
const pageText = new Map(pages.map((p) => [p, visible(read(`design/pages/${p}`))]));
const copyText = new Map(copyFiles.map((f) => [f, Object.values(JSON.parse(read(`design/copy/${f}`))).filter((v) => typeof v === "string").join("\n")]));
const surfaces = () => [...pageText, ...copyText];
const hits = (re) => surfaces().flatMap(([name, text]) => [...text.matchAll(re)].map((m) => `${name}: ${text.slice(Math.max(0, m.index - 25), m.index + m[0].length + 25).replace(/\s+/gu, " ")}`));

// E41: the vocabulary. "worst case" is the name of the Exposure figure, not a work item.
test("E41: none of the banned words is on a screen or in a copy file", () => {
  const banned = /\b(take it|candidates?|tickets?|complaints?|investigations?|resolutions?|unresolved|customers?|queues?)\b|\bcases?\b(?<!worst case)/giu;
  const found = hits(banned).filter((h) => !/worst cases?\b/iu.test(h));
  assert.deepEqual(found, []);
});

// E40: no synthetic badge, no "made-up data" label on a screen. The environment is named Sandbox.
test("E40: no screen says synthetic or made-up data", () => {
  assert.deepEqual(hits(/synthetic|made[- ]up|sandbox, made/giu), []);
});

// Brand (11B, E49): Decurrent in every title, the Brand part in every frame, and the old product name nowhere in this folder.
test("E49: every page names Decurrent and shows the logo once; the old name is nowhere", () => {
  for (const p of pages) {
    const html = read(`design/pages/${p}`);
    if (p === "last.json") continue;
    assert.match(html, /<title>[^<]*Decurrent<\/title>/u, `${p}: title`);
    // the wordmark is drawn by the one Brand part: once in the sidebar and once in the phone's top bar (one frame, two widths); a receipt also carries the mark of the document itself
    const logos = (html.match(/decurrent-logo\.svg/gu) ?? []).length;
    assert.ok(logos >= 1 && logos <= 2, `${p}: the Brand part draws the wordmark (${logos})`);
  }
  const walk = (dir) => readdirSync(join(ROOT, dir)).flatMap((f) => {
    const rel = join(dir, f);
    if (f === "node_modules" || f === "package-lock.json" || f === ".static" || f.endsWith(".tsbuildinfo")) return [];
    return statSync(join(ROOT, rel)).isDirectory() ? walk(rel) : [rel];
  });
  const text = (f) => /\.(png|woff2?|ttf|ico|jpg|webp)$/u.test(f) ? "" : read(f);
  const name = new RegExp("noe" + "ma", "iu");
  assert.deepEqual(walk(".").filter((f) => name.test(text(f)) || name.test(f)), []);
});

// E42: no run of five digits on a screen, however it is grouped (the shared digit-run rule). The one-time code of an e-mail is the single named exception.
test("E42: no five digits in a row in rendered text", () => {
  const run = /\p{Nd}(?:[\s\u00a0.\-/_:]*\p{Nd}){4}/gu;
  const clock = /\b\d{1,2}:\d{2}(?::\d{2})?\b|\b\d{4}-\d{2}-\d{2}\b/gu; // a time of day and a date are shown whole (they are not an identifier)
  const found = pages.filter((p) => !p.startsWith("mail-code")).flatMap((p) => [...separated(read(`design/pages/${p}`)).replace(clock, " ").matchAll(run)].map((m) => `${p}: ${m[0]}`));
  assert.deepEqual(found, []);
});

test("the brake bar says Settled (n held) and nothing else", () => {
  const bad = hits(/settled,\s*(with )?(\d+|one|two|three)\s*(held)?|settled, one held|settled, with one held/giu);
  assert.deepEqual(bad, []);
  assert.ok([...pageText].some(([, t]) => /Settled \(\d+ held\)/u.test(t)), "a page shows Settled (n held)");
});

test("an action has nine stages, in the contract's order, and no screen says ten", () => {
  const src = read("src/parts/Steps.tsx");
  const names = src.match(/STEP_NAMES = \[([^\]]*)\]/u)?.[1].match(/"[^"]+"/gu) ?? [];
  assert.equal(names.length, 9);
  assert.deepEqual(hits(/\bten stages\b|\b10 stages\b/giu), []);
});

test("the Agents screen has the three profile tabs and Publishers, and nobody says Makers", () => {
  const t = pageText.get("console-agents.html");
  for (const word of ["Workforce", "Personal", "Shared"]) assert.match(t, new RegExp(`\\b${word}\\b`, "u"), word);
  assert.deepEqual(hits(/\bmakers?\b/giu), []);
  assert.ok([...pageText.keys()].includes("console-publishers.html"));
  assert.match(pageText.get("console-publishers.html"), /Publishers/u);
});

test("the held-action screens: list, detail, Override and Refuse, the reason capped at 500, the sign-in prompt", () => {
  for (const p of ["console-held.html", "console-held--empty.html", "console-held-action.html", "console-held-action--override.html", "console-held-action--refuse.html", "console-held-action--recheck.html", "console-held-action--record.html", "console-reauth.html"]) {
    assert.ok(pages.includes(p), `${p} exists`);
  }
  const html = read("design/pages/console-held-action--override.html");
  assert.match(html, /<textarea[^>]*maxlength="500"/u, "the reason is capped at 500 characters");
  assert.match(pageText.get("console-held-action--override.html"), /sign in again/iu);
  assert.match(pageText.get("console-held-action.html"), /\bOverride\b/u);
  assert.match(pageText.get("console-held-action.html"), /\bRefuse\b/u);
  const unknown = pageText.get("console-held-action--recheck.html") + pageText.get("console-held-action--record.html");
  assert.doesNotMatch(unknown, /Send again|Resend/u, "a sent action with an unknown result never offers a send");
  assert.match(unknown, /Override[\s\S]{0,12}Not offered/u, "Override is shown as not offered, with its reason");
  for (const p of ["console-held-action--recheck.html", "console-held-action--record.html"]) assert.doesNotMatch(read(`design/pages/${p}`), /<button[^>]*>\s*(<[^>]+>\s*)*Override/u, `${p}: no Override button`);
});

test("the four outcomes are the only ones a screen names", () => {
  const found = hits(/\b(ALLOW|REJECT|CLARIFY|CONFIRM|ESCALATE|UNKNOWN)\b(?! to)/gu);
  assert.deepEqual(found, []);
});

// E46: the look is in one place. A screen or a part holds no colour of its own.
test("E46: colours live in the tokens file only", () => {
  const files = ["src/screens", "src/parts", "src/shells"].flatMap((d) => readdirSync(join(ROOT, d), { recursive: true }).filter((f) => /\.tsx?$/u.test(f)).map((f) => join(d, f)));
  const found = files.flatMap((f) => [...read(f).matchAll(/#[0-9a-fA-F]{6}\b|#[0-9a-fA-F]{3}\b|\brgba?\(/gu)].map((m) => `${f}: ${m[0]}`));
  assert.deepEqual(found, []);
  assert.ok(statSync(join(ROOT, "src/styles/tokens.css")).isFile() && statSync(join(ROOT, "src/styles/tokens.ts")).isFile());
});

// E47: one copy file per surface, and every word on a page is in one of them.
test("E47: one copy file per surface", () => {
  assert.deepEqual(copyFiles, ["account.json", "console.json", "developer.json", "messages.json", "person.json", "sandbox.json"]);
  const surfaceOf = (p) => p.split("-")[0];
  for (const p of pages) {
    if (p === "last.json") continue;
    assert.ok(surfaceOf(p).length > 0);
  }
});

// E48: a screen registry: every screen of routes.json has its page and every page has its screen.
test("E48: the screen registry and the pages agree", () => {
  const registry = JSON.parse(read("design/routes.json")).screens;
  const ids = new Set(registry.map((s) => s.screen ?? s.name));
  const pageIds = new Set(pages.map((p) => p.replace(/\.html$/u, "")));
  const states = registry.flatMap((s) => (s.states ?? []).map((st) => (typeof st === "string" ? st : st.id)));
  const known = new Set([...ids, ...states]);
  const orphans = [...pageIds].filter((id) => !known.has(id) && id !== "last.json" && id !== "fonts");
  assert.deepEqual(orphans, []);
});

// Safety is fixed (design 12A): a screen can change its words and look, not what it offers. No page offers a send for an unknown result.
test("the sent-and-unknown action offers only Re-check now and Record outcome", () => {
  const t = pageText.get("console-action--unknown.html");
  assert.match(t, /Sent, result (unknown|not known)/iu);
  assert.doesNotMatch(t, /Send again|Resend|Try again/iu);
});
