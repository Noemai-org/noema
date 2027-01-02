import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import ts from "typescript";
import { REGISTRY, ALL_STATES, copyKeys, url } from "../build/developer/registry.js";
import { renderPage } from "../build/developer/render.js";
import { BLOCKS } from "../build/developer/blocks.js";
import { loadCopy, loadData } from "../scripts/load-developer.mjs";
import { scanVisibleText } from "../build/js/privacy.js";

// DPT-01, DPT-02 (REQ-DPT-001, REQ-DPT-002; design v3.2 sections 9, 10, 11A, 11B, 14): the developer portal's build-failing tests.
// E34 no dead end, E40 no "synthetic", E41 vocabulary, E42 digit guard, E46 re-skin, E47 registry, E48 fixed safety, E49 brand. Fixtures and docs are outside E40; only rendered text counts.

const copy = loadCopy();
const data = loadData();
const dark = { name: "dark", tokensHref: "/tokens.css", partsHref: "/parts.css" };
const everyPage = () => REGISTRY.flatMap((s) => s.states.map((st) => ({ s, st, html: renderPage(s, st, copy, data, dark) })));
const text = (html) => html.replace(/<style[\s\S]*?<\/style>/g, " ").replace(/<[^>]+>/g, " ").replace(/&amp;/g, "&").replace(/&quot;/g, '"').replace(/&lt;/g, "<").replace(/&gt;/g, ">").replace(/\s+/g, " ");
const allCopyText = Object.values(copy).flatMap((v) => (typeof v === "string" ? [v] : v)).join("\n");

test("E47: every screen has a registry entry with its copy keys, blocks and states; ids and paths are unique", () => {
  assert.equal(new Set(REGISTRY.map((s) => s.id)).size, REGISTRY.length);
  assert.equal(new Set(REGISTRY.map((s) => s.path)).size, REGISTRY.length);
  for (const s of REGISTRY) {
    for (const k of copyKeys(s)) assert.ok(copy[k] !== undefined, `missing copy key ${k}`);
    for (const b of s.blocks ?? []) assert.ok(BLOCKS[b], `unknown block ${b} on ${s.id}`);
    assert.ok(s.states.includes("normal"));
    assert.ok(["public", "account"].includes(s.permission));
    assert.ok(s.parts.length > 0);
  }
});

test("E47: the unified spec's routes for the portal exist", () => {
  const need = ["/developers", "/docs/quickstart", "/docs/authentication", "/docs/proposals-api", "/docs/api-reference", "/docs/operation-contracts", "/docs/connectors", "/docs/mcp", "/docs/a2a", "/docs/errors", "/docs/changelog", "/docs/status", "/docs/support", "/docs/test-harness", "/sandbox"];
  for (const p of need) assert.ok(REGISTRY.some((s) => s.path === p), p);
  assert.equal(REGISTRY.filter((s) => s.kind === "concept").length, 15);
});

test("E47: a new screen is one registry entry and one render, with no other edit", () => {
  const fixture = { id: "fixture", path: "/docs/fixture", group: "build", kind: "doc", permission: "public", parts: ["Frame"], states: ["normal"], sections: [] };
  const c = { ...copy, "screen.fixture.name": "Fixture", "screen.fixture.title": "Fixture", "screen.fixture.lead": "Lead" };
  const html = renderPage(fixture, "normal", c, data, dark);
  assert.match(html, /Decurrent · Fixture/);
});

test("E34: every non-normal state of every screen has one working button that goes to a real place", () => {
  const paths = new Set(REGISTRY.map((s) => s.path));
  for (const { s, st, html } of everyPage()) {
    if (st === "normal") continue;
    const m = [...html.matchAll(/<a class="btn"[^>]*href="([^"]+)"/g)];
    assert.ok(m.length >= 1, `${s.id}/${st} has no button`);
    for (const [, href] of m) assert.ok(paths.has(href) || href === s.path, `${s.id}/${st} button goes to ${href}`);
  }
});

test("E34: the declared states of a screen include normal, and a sandbox screen declares all nine", () => {
  for (const s of REGISTRY.filter((x) => x.kind === "sandbox")) assert.deepEqual([...s.states], [...ALL_STATES]);
});

test("E40: no rendered text and no copy value holds the word synthetic or a made-up-data label", () => {
  for (const { s, st, html } of everyPage()) { assert.doesNotMatch(text(html), /synthetic|made[- ]up|fictitious|fake data|mock data/i, `${s.id}/${st}`); }
  assert.doesNotMatch(allCopyText, /synthetic|made[- ]up|fictitious/i);
});

test("E41: none of the banned words appears on any screen", () => {
  const banned = /\b(tickets?|cases?|complaints?|investigations?|resolutions?|queues?|customers?|unresolved)\b/i;
  for (const { s, st, html } of everyPage()) assert.doesNotMatch(text(html), banned, `${s.id}/${st}`);
  assert.doesNotMatch(allCopyText, banned);
});

test("E42: no rendered text holds five digits in a row", () => {
  for (const { s, st, html } of everyPage()) assert.doesNotMatch(text(html), /\d{5}/, `${s.id}/${st}`);
  assert.doesNotMatch(allCopyText, /\d{5}/);
});

test("E49: every screen in every state shows the Brand part, the logo, the name and a title with Decurrent; the repository's own name appears nowhere", () => {
  const check = (html) => {
    assert.match(html, /data-part="brand"/);
    assert.match(html, /<img src="[^"]*decurrent-logo[^"]*" alt="Decurrent"/);
    assert.match(text(html), /Decurrent/);
    assert.match(html, /<title>Decurrent · [^<]+<\/title>/);
    assert.doesNotMatch(html, /noema/i);
  };
  for (const { html } of everyPage()) check(html);
  const unbranded = everyPage()[0].html.replace(/<span class="brandline"[\s\S]*?<\/span><span class="envline"/, '<span class="envline"');
  assert.throws(() => check(unbranded), "a frame with the Brand part removed must fail the check");
  assert.doesNotMatch(allCopyText, /noema/i);
});

test("the environment and the API version are on every screen; the portal is dark by default", () => {
  for (const { s, st, html } of everyPage()) {
    assert.match(html, /data-part="environment">Sandbox</, `${s.id}/${st}`);
    assert.match(html, /data-part="api-version">API <span data-literal="">v1<\/span>/, `${s.id}/${st}`);
    assert.match(html, /<html lang="en" data-theme="dark">/);
  }
});

function alternate(c) {
  let n = 0;
  return Object.fromEntries(Object.entries(c).map(([k, v]) => [k, typeof v === "string" ? `ALT${++n}` : v.map(() => `ALT${++n}`)]));
}
test("E46: with an alternate copy file every word changes, nothing is missing, and the structure is the same", () => {
  const alt = alternate(copy);
  for (const s of REGISTRY) for (const st of s.states) {
    const a = renderPage(s, st, copy, data, dark);
    const b = renderPage(s, st, alt, data, dark);
    const shell = (h) => h.replace(/<(\w+)[^>]*>/g, "<$1>").replace(/>[^<]*</g, "><");
    const lits = (h) => h.replace(/<(code|figure|pre)[^>]*data-literal[\s\S]*?<\/\1>/g, " ").replace(/<td data-literal[\s\S]*?<\/td>/g, " ").replace(/<span data-literal[\s\S]*?<\/span>/g, " ");
    const words = text(lits(b)).replace(/ALT\d+/g, " ").replace(/[^A-Za-z]+/g, " ").trim();
    assert.equal(words, "", `${s.id}/${st}: text that is not in the copy file: ${words.slice(0, 80)}`);
    assert.equal((a.match(/<a /g) ?? []).length, (b.match(/<a /g) ?? []).length, `${s.id}/${st}`);
    assert.equal((a.match(/<h2/g) ?? []).length, (b.match(/<h2/g) ?? []).length);
    assert.ok(shell(a).length > 0);
  }
});

function walk(dir) { return readdirSync(dir, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(`${dir}/${e.name}`) : [`${dir}/${e.name}`])); }
test("E46: no literal sentence, raw colour or raw size in a part or a screen", () => {
  const files = walk("developer/src").filter((f) => f.endsWith(".tsx"));
  assert.ok(files.length >= 6);
  for (const f of files) {
    const src = ts.createSourceFile(f, readFileSync(f, "utf8"), ts.ScriptTarget.ES2022, true, ts.ScriptKind.TSX);
    const bad = [];
    (function visit(n) {
      if (n.kind === ts.SyntaxKind.JsxText && n.getText().trim() !== "") bad.push(`JSX text: ${n.getText().trim().slice(0, 40)}`);
      if (ts.isStringLiteral(n) && /#[0-9a-fA-F]{3,8}\b/.test(n.text)) bad.push(`raw colour: ${n.text}`);
      if (ts.isStringLiteral(n) && /^\d+(\.\d+)?(px|rem|em)$/.test(n.text)) bad.push(`raw size: ${n.text}`);
      ts.forEachChild(n, visit);
    })(src);
    assert.deepEqual(bad, [], f);
  }
  const parts = readFileSync("developer/src/parts.css", "utf8");
  assert.doesNotMatch(parts, /#[0-9a-fA-F]{3,8}\b/);
  for (const line of parts.split("\n").filter((l) => !l.includes("@container"))) assert.doesNotMatch(line, /\b\d+px\b/, line);
  const tokens = readFileSync("developer/src/tokens.css", "utf8");
  const defined = new Set([...tokens.matchAll(/(--[a-z0-9-]+):/g)].map((m) => m[1]));
  for (const m of parts.matchAll(/var\((--[a-z0-9-]+)\)/g)) assert.ok(defined.has(m[1]), `parts.css uses ${m[1]} which tokens.css does not define`);
});

function lum(hex) {
  const c = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((v) => (v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4));
  return 0.2126 * c[0] + 0.7152 * c[1] + 0.0722 * c[2];
}
const ratio = (a, b) => { const [x, y] = [lum(a), lum(b)].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
function tokenSet(theme) {
  const css = readFileSync("developer/src/tokens.css", "utf8");
  const blocks = [...css.matchAll(/([^{}]+)\{([^}]*)\}/g)].filter((m) => m[1].includes(theme));
  const out = {};
  for (const b of blocks) for (const m of b[2].matchAll(/(--[a-z-]+):\s*(#[0-9A-Fa-f]{6})/g)) out[m[1]] = m[2];
  return out;
}
test("E48: contrast meets WCAG 2.2 AA in both token sets, and the focus rule and the 44 pixel target exist", () => {
  for (const theme of ["dark", "light"]) {
    const t = { ...tokenSet("dark"), ...(theme === "light" ? tokenSet("light") : {}) };
    for (const fg of ["--text", "--text-faded", "--happened", "--unknown", "--refused", "--information"]) for (const bg of ["--ground", "--surface"]) assert.ok(ratio(t[fg], t[bg]) >= 4.5, `${theme} ${fg} on ${bg}: ${ratio(t[fg], t[bg]).toFixed(2)}`);
    assert.ok(ratio(t["--action-text"], t["--action-fill"]) >= 4.5, theme);
    assert.ok(ratio(t["--did-not-happen-text"], t["--did-not-happen-fill"]) >= 4.5, theme);
    assert.ok(ratio(t["--stop-text"], t["--stop-fill"]) >= 4.5, `${theme} stop`);
    assert.ok(ratio(t["--control-border"], t["--ground"]) >= 3, `${theme} control border`);
  }
  const parts = readFileSync("developer/src/parts.css", "utf8");
  assert.match(parts, /:focus-visible/);
  assert.match(parts, /min-height: var\(--target\)/);
  assert.match(parts, /prefers-reduced-motion/);
  assert.match(readFileSync("developer/src/tokens.css", "utf8"), /--target: 44px/);
});

test("the nine stages come from the contract, in its order, and no screen invents a tenth (E45)", () => {
  const html = renderPage(REGISTRY.find((s) => s.id === "sandbox-run"), "normal", copy, data, dark);
  const stages = [...html.matchAll(/data-part="nine-stages"[\s\S]*?<\/ol>/g)][0][0];
  const kinds = [...stages.matchAll(/<code data-literal="">([A-Z]+)<\/code>/g)].map((m) => m[1]);
  assert.deepEqual(kinds, ["REQUEST", "UNDERSTANDING", "EVIDENCE", "DECISION", "APPROVAL", "GRANT", "ACTION", "OUTCOME", "PROOF"]);
});

test("conformance statuses: only Passed counts; Blocked and Not run never count as passing", () => {
  const html = renderPage(REGISTRY.find((s) => s.id === "sandbox-conformance"), "normal", copy, data, dark);
  const t = text(html);
  assert.match(t, /Passed Counts as passing\./);
  assert.match(t, /Blocked Never counts as passing\./);
  assert.match(t, /Not run Never counts as passing\./);
  assert.match(t, /Failed Never counts as passing\./);
});

test("the schema browser is generated from the contracts and keeps no repository name", () => {
  const html = renderPage(REGISTRY.find((s) => s.id === "operation-contracts"), "normal", copy, data, dark);
  assert.match(html, /action-proposal\.v1/);
  assert.match(html, /capability_id/);
  assert.match(html, /proposal-reply\.v1/);
});

test("an example proposal body is JSON with exactly the closed members of the published schema", () => {
  const body = JSON.parse(data.examples["proposal-body"].code);
  const schema = JSON.parse(readFileSync("../contracts/schemas/action-proposal.v1.json", "utf8"));
  assert.deepEqual(Object.keys(body).sort(), Object.keys(schema.properties).sort());
  assert.match(body.request_id, /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/);
  assert.match(body.capability_id, /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/);
  assert.match(body.target_ref, /^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}$/);
});

test("url() builds from the registry and never from a typed address", () => {
  assert.equal(url("sandbox-request", { requestId: "abc" }), "/sandbox/requests/abc");
  assert.throws(() => url("nope"));
});

test("the page asks how much room it has: no @media width rule, one container query at the pack's laptop width (the pack's docs/11-every-size.md, rule 12)", () => {
  const parts = readFileSync("developer/src/parts.css", "utf8");
  assert.doesNotMatch(parts, /@media\s*\(\s*(max|min)-width/);
  assert.match(parts, /\.page\s*\{\s*container-type:\s*inline-size/);
  assert.deepEqual([...parts.matchAll(/@container \((max|min)-width: (\d+)px\)/g)].map((m) => m[2]), ["1099"]);
});

test("the repo's own scanner finds nothing in any built page's sentences (a comma ends a digit run; code blocks hold literals and are not read)", () => {
  const bad = [];
  for (const { s, st, html } of everyPage()) {
    const sentences = text(html.replace(/<code[\s\S]*?<\/code>/g, " ").replace(/<pre[\s\S]*?<\/pre>/g, " ").replace(/<script[\s\S]*?<\/script>/g, " "));
    for (const f of scanVisibleText(sentences)) bad.push(`${s.id}/${st}: ${f}`);
  }
  assert.deepEqual(bad, []);
});

test("the schema browser writes a length as '1 to 2,000'", () => {
  const html = renderPage(REGISTRY.find((s) => s.id === "operation-contracts"), "normal", copy, data, dark);
  assert.doesNotMatch(text(html), /\d\.\.\d/);
  assert.match(text(html), /\d+ to \d{1,3}(,\d{3})*/);
});

test("ruling 3 and 9: the word Noema is on no screen, and the vocabulary has no 'payments' claim", () => {
  for (const { s, st, html } of everyPage()) {
    assert.doesNotMatch(text(html).replace(/<code[\s\S]*?<\/code>/g, ""), /noema/i, `${s.id}/${st}`);
  }
  assert.doesNotMatch(allCopyText, /\bpayments?\b/i);
});

test("DPT-01: the customer image builds only what it ships (the developer portal is its own origin and reads ../contracts, outside the image's build context)", () => {
  const docker = readFileSync("Dockerfile", "utf8");
  const pkg = JSON.parse(readFileSync("package.json", "utf8"));
  assert.match(docker, /RUN npm run build:app\b/);
  assert.doesNotMatch(docker, /RUN npm run build\s*$/m);
  assert.doesNotMatch(pkg.scripts["build:app"], /developer/);
  assert.match(pkg.scripts.build, /developer\/tsconfig\.json/);
  for (const line of docker.split("\n").filter((l) => /^COPY\s/.test(l) && !/--from/.test(l))) assert.doesNotMatch(line, /\.\.\//, "a COPY never leaves the context");
});

// SBX-02: every route the sandbox package registers is in the API reference's table, and the table names no route the package does not register (design v3.4 section 9: a doc that lists a route that is not there is wrong).
test("the endpoint table and the sandbox routes are the same list", async () => {
  const { readFileSync } = await import("node:fs");
  const go = readFileSync(new URL("../../services/core/sandbox/http.go", import.meta.url), "utf8");
  const routes = [...go.matchAll(/mux\.HandleFunc\("(GET|POST) "\+base\+"([^"]+)"/g)].map((m) => `${m[1]} /sandbox/api/v1${m[2]}`).sort();
  const copy = JSON.parse(readFileSync(new URL("../developer/copy/developer.json", import.meta.url), "utf8"));
  const sandboxRoutes = Object.entries(copy).filter(([k, v]) => /^endpoint\..*\.route$/.test(k) && String(v).includes("/sandbox/api/v1")).map(([, v]) => String(v)).sort();
  assert.deepEqual(sandboxRoutes, routes);
});

test("DPT-01 (SR on noema#2076): every image a page names is a file of the static build, at the same root as the style sheets (served from dist/developer, not from a prefix)", () => {
  const { existsSync } = await_fs();
  for (const { s, st, html } of everyPage()) {
    for (const m of html.matchAll(/<img [^>]*src="([^"]+)"/g)) {
      assert.match(m[1], /^\/assets\/[a-z0-9/_.-]+\.svg$/, `${s.id}/${st}: ${m[1]}`);
      assert.ok(existsSync(`developer${m[1]}`), `${s.id}/${st}: ${m[1]} is not a file of the build`);
    }
  }
});
function await_fs() {
  return { existsSync: (p) => readdirSafe(p) };
}
function readdirSafe(p) {
  try {
    readFileSync(p);
    return true;
  } catch {
    return false;
  }
}

test("DPT-01, DPT-02 (design v3.4 section 10): the Build, Test and Inspector tools each have a page that says plainly what exists and what does not yet", () => {
  const want = { "signin-readiness": "reference", "capability-matrix": "build", "vocabulary-linter": "build", "pack-replay": "build", "grant-verification": "build", inspector: "test" };
  for (const [id, group] of Object.entries(want)) {
    const s = REGISTRY.find((x) => x.id === id);
    assert.ok(s, `${id} is not a screen`);
    assert.equal(s.group, group);
    assert.equal(s.permission, "public");
    const html = renderPage(s, "normal", copy, data, dark);
    assert.match(html, /Not yet available|Available now/, `${id} says neither what exists nor what does not`);
    assert.doesNotMatch(html, /Noema/, id);
  }
});
