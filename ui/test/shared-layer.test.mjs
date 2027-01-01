import test from "node:test";
import assert from "node:assert/strict";
import { readFileSync, readdirSync } from "node:fs";
import { createElement as h } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import {
  COPY, hasDigitRun, PART_STATES, SCREENS, SURFACES, TOKEN_NAMES, MissingKey, copyOf, checkWords, renderScreen, shown, withCount,
  ActingForBanner, ActivityRow, AgentCard, BrakeBar, ConfirmationPacket, ConsentGroup, Panel, ReceiptLine, StageList, StateMessage, StopPanel, Table, TargetPick, Button,
} from "../build/shared/index.js";

// UI-shared-layer (design v3.3 sections 11 and 11A; tests E34, E40 to E42, E46 to E49): the shared tokens, parts, copy mechanism and screen registry, tested over the layer and the sample screens. SYNTHETIC fixtures only.
const SRC = new URL("../shared/src/", import.meta.url);
const read = (p) => readFileSync(new URL(p, SRC), "utf8");
const files = (dir, ext) => readdirSync(new URL(dir, SRC)).filter((f) => f.endsWith(ext)).map((f) => `${dir}${f}`);
const html = (el) => renderToStaticMarkup(el);
const SESSION = { permissions: ["console.read"] };
const PACKET = { agentName: "Procurement agent", madeBy: "Made by Example Publisher", approved: true, doing: "Pay one invoice", recordName: "Invoice 4410", verifiedFact: "the supplier matches", keyValues: [{ label: "Amount", value: "120.00" }], undoable: false, answerAction: "/person/answer" };
const dataFor = (e) => (e.surface === "person" ? PACKET : {});
const render = (copy, e, state = "normal", brake = { status: "settled", count: 1 }) => html(renderScreen({ registry: SCREENS, route: e.route, copy, session: SESSION, state, data: dataFor(e), brake }));

// An alternate copy file: the same keys, different values (E46). An alternate tokens file: the same names, different values.
const altBundle = Object.fromEntries(SURFACES.map((s) => [s, Object.fromEntries(Object.entries(COPY[s]).map(([k, v]) => [k, `«${v.replaceAll("{n}", "{n}")}»`]))]));
const real = copyOf(COPY), alt = copyOf(altBundle);
const skeleton = (s) => s.replace(/>[^<]+</gu, "><").replace(/(aria-label|alt|title)="[^"]*"/gu, "");

test("E40 E41 E42: the words check passes the copy files and catches each rule", () => {
  assert.deepEqual(checkWords(COPY), []);
  const mutant = (text) => checkWords({ ...COPY, console: { ...COPY.console, "x.y": text } }).map((f) => f.rule);
  assert.deepEqual(mutant("A synthetic view"), ["E40"]);
  assert.deepEqual(mutant("Open the ticket"), ["E41"]);
  assert.deepEqual(mutant("Welcome to " + "Noe" + "ma"), ["brand"]);
  assert.deepEqual(mutant("Account 1234 5678 9"), ["E42"]);
  assert.deepEqual(mutant("Opened at 09:15:42"), ["E42"], "a time of day is a run under the shared rule");
});

test("the copy lookup refuses a missing key and never an empty page", () => {
  assert.throws(() => real.t("console", "no.such.key"), MissingKey);
  assert.equal(real.t("console", "brand.name"), "Decurrent");
  assert.deepEqual(SURFACES, ["console", "person", "developer", "sandbox", "signin"]);
});

test("E46: every registered screen renders under the alternate copy with the same structure and no missing key", () => {
  for (const e of SCREENS) for (const state of PART_STATES) {
    const a = render(real, e, state), b = render(alt, e, state);
    assert.equal(skeleton(a), skeleton(b), `${e.route} ${state}`);
    assert.ok(b.includes("«"), `${e.route} ${state}: the alternate words are shown`);
  }
});

test("E46: no raw hex, size, spacing or sentence in a part, a screen, the frame or the parts stylesheet; every var() is a token", () => {
  const sources = [...files("parts/", ".ts"), ...files("screens/", ".ts"), "frame.ts", "registry.ts"];
  const found = [];
  for (const f of sources) {
    const code = read(f).replace(/\/\*[\s\S]*?\*\/|\/\/.*$/gmu, "");
    if (/#[0-9a-fA-F]{3,8}\b|\brgba?\(|\d(?:px|rem|em)\b/u.test(code)) found.push(`${f}: a raw value`);
    for (const m of code.matchAll(/"((?:[^"\\\n]|\\.)*)"/gu)) if (/^[A-Z]/u.test(m[1]) && /\s/u.test(m[1]) && /[a-z]/u.test(m[1])) found.push(`${f}: a sentence "${m[1].slice(0, 40)}"`);
  }
  const css = read("parts.css").replace(/\/\*[\s\S]*?\*\//gu, "");
  if (/#[0-9a-fA-F]{3,8}\b|\brgba?\(|\d(?:px|rem|em|ms|s)\b/u.test(css)) found.push("parts.css: a raw value");
  assert.deepEqual(found, []);
  const defined = new Set([...read("tokens.css").matchAll(/--([a-z0-9-]+):/gu)].map((m) => m[1]));
  for (const n of TOKEN_NAMES) assert.ok(defined.has(n), `tokens.css lacks ${n}`);
  for (const m of css.matchAll(/var\(--([a-z0-9-]+)\)/gu)) assert.ok(defined.has(m[1]), `parts.css uses an undefined token ${m[1]}`);
  // an alternate tokens file: every name kept, every value replaced; the parts still resolve every name
  const alt2 = read("tokens.css").replace(/(--[a-z0-9-]+:\s*)[^;]+;/gu, "$1inherit;");
  const names2 = new Set([...alt2.matchAll(/--([a-z0-9-]+):/gu)].map((m) => m[1]));
  for (const m of css.matchAll(/var\(--([a-z0-9-]+)\)/gu)) assert.ok(names2.has(m[1]));
});

test("E47: the registry is complete, and a new screen is one entry plus one file with no other edit", () => {
  for (const e of SCREENS) {
    assert.ok(e.route.startsWith("/") && e.parts.length > 0 && e.copyKeys.length > 0 && "permission" in e, e.route);
    for (const s of PART_STATES) assert.ok(e.states[s], `${e.route} lacks the state ${s}`);
    for (const k of [e.nameKey, ...e.copyKeys]) assert.doesNotThrow(() => real.t(e.surface, k), `${e.route}: ${k}`);
  }
  assert.equal(new Set(SCREENS.map((e) => e.route)).size, SCREENS.length);
  const screenFiles = files("screens/", ".ts").length;
  assert.equal(screenFiles, SCREENS.length, "every screen file has its registry entry and every entry its file");
  // a fixture screen added as one entry and one function: it is routed, navigated, branded and gated with no shell edit
  const fixture = { route: "/console/fixture", surface: "console", nameKey: "home.name", permission: "console.read", nav: true, parts: ["Panel"], copyKeys: ["home.title"], states: SCREENS[0].states, render: () => h(Button, { label: "x", href: "/" }) };
  const registry = [...SCREENS, fixture];
  const out = html(renderScreen({ registry, route: "/console/fixture", copy: real, session: SESSION }));
  assert.ok(out.includes('href="/console/fixture"') && out.includes("Decurrent"));
  assert.ok(!html(renderScreen({ registry, route: "/console/fixture", copy: real, session: { permissions: [] } })).includes('href="/console/fixture"'), "without the permission it is not in the navigation");
});

test("a page that is not there and a page the session may not use are one answer", () => {
  const none = html(renderScreen({ registry: SCREENS, route: "/console/nothing", copy: real, session: { permissions: [] } }));
  const denied = html(renderScreen({ registry: SCREENS, route: "/console/sample", copy: real, session: { permissions: [] } }));
  assert.equal(none, denied);
});

test("E49: every screen in every state carries the Brand part, the logo asset, the name and a Decurrent title; the old name is nowhere", () => {
  const OLD = new RegExp("noe" + "ma", "iu");
  const branded = (out) => {
    assert.match(out, /<title>[^<]*Decurrent<\/title>/u);
    assert.match(out, /class="ds-brand"/u);
    assert.match(out, /decurrent-logo\.svg/u);
    assert.match(out, />Decurrent</u);
    assert.doesNotMatch(out, OLD);
  };
  for (const e of SCREENS) for (const state of PART_STATES) branded(render(real, e, state));
  assert.throws(() => branded(render(real, SCREENS[0]).replace(/<a class="ds-brand".*?<\/a>/u, "")), "an unbranded screen fails");
  assert.throws(() => branded(render(real, SCREENS[0]).replace("Decurrent", "Other")), "a screen with another name fails");
});

const STATE_WORDS = Object.fromEntries([...PART_STATES.filter((s) => s !== "normal"), "next"].map((s) => [s, s === "next" ? { label: "Go on", href: "/next" } : `words for ${s}`]));
test("E34: no state of any part is a dead end", () => {
  const parts = {
    Panel: (state) => h(Panel, { title: "t", state, stateWords: STATE_WORDS }),
    Table: (state) => h(Table, { caption: "c", columns: ["a"], rows: [["b"]], state, stateWords: STATE_WORDS }),
    StageList: (state) => h(StageList, { label: "l", stages: [{ name: "n", reached: true }], notReached: "x", state, stateWords: STATE_WORDS }),
    StopPanel: (state) => h(StopPanel, { title: "t", scope: "s", armed: false, arm: "a", confirm: "c", cancel: "x", action: "/stop", cancelHref: "/", state, stateWords: STATE_WORDS }),
    ConfirmationPacket: (state) => h(ConfirmationPacket, { state, stateWords: STATE_WORDS, words: Object.fromEntries(["heading", "agentLead", "approved", "notApproved", "doingLead", "recordLead", "verifiedLead", "valuesLead", "undoable", "notUndoable", "no", "yes", "details"].map((k) => [k, k])), data: { agent: { name: "a", madeBy: "m", enterpriseApproved: true }, doing: "d", record: { name: "r", verifiedFact: "f" }, keyValues: [], undoable: true, answerAction: "/a" } }),
    TargetPick: (state) => h(TargetPick, { name: "p", legend: "l", options: [], none: "none", state, stateWords: STATE_WORDS }),
    ConsentGroup: (state) => h(ConsentGroup, { legend: "l", choices: [], state, stateWords: STATE_WORDS }),
    AgentCard: (state) => h(AgentCard, { state, stateWords: STATE_WORDS, words: Object.fromEntries(["publisher", "looksAt", "changesAlone", "limits", "expires", "lastActivity", "enterprise", "yours", "none"].map((k) => [k, k])), data: { name: "n", publisher: "p", looksAt: [], changesAlone: [], limits: [], expires: "e", lastActivity: "l", enterpriseRestrictions: [], personGrants: [] } }),
  };
  for (const [name, make] of Object.entries(parts)) for (const state of PART_STATES) {
    const out = html(make(state));
    if (state === "normal") continue;
    assert.ok(out.includes(`words for ${state}`), `${name} ${state}: says it`);
    assert.ok(out.includes('href="/next"'), `${name} ${state}: a way on`);
  }
});

test("the principal's parts: equal Yes and No never preselected, no countdown, the packet before the buttons, details below", () => {
  const out = render(real, SCREENS.find((e) => e.surface === "person"));
  assert.equal([...out.matchAll(/ds-button-equal/gu)].length, 2);
  assert.match(out, /<button[^>]*value="no"[^>]*name="answer"/u);
  assert.match(out, /<button[^>]*value="yes"[^>]*name="answer"/u);
  assert.doesNotMatch(out, /\sautofocus|\schecked[\s=>]|\sdisabled[\s=>]|countdown|<[^>]*seconds/iu);
  assert.ok(out.indexOf("Procurement agent") < out.indexOf('value="no"') && out.indexOf("Invoice 4410") < out.indexOf('value="no"') && out.indexOf("120.00") < out.indexOf('value="no"'));
  const withDetails = html(h(ConfirmationPacket, { state: "normal", stateWords: STATE_WORDS, words: Object.fromEntries(["heading", "agentLead", "approved", "notApproved", "doingLead", "recordLead", "verifiedLead", "valuesLead", "undoable", "notUndoable", "no", "yes", "details"].map((k) => [k, k])), data: { agent: { name: "a", madeBy: "m", enterpriseApproved: false }, doing: "d", record: { name: "r", verifiedFact: "f" }, keyValues: [], undoable: false, answerAction: "/a" }, details: h("p", null, "more") }));
  assert.ok(withDetails.indexOf('value="yes"') < withDetails.indexOf("<details"));
});

test("TargetPick has None of these last and nothing preselected; ConsentGroup switches nothing on and Look is not pre-selected", () => {
  const pick = html(h(TargetPick, { name: "t", legend: "Which", options: [{ id: "a", facts: [{ label: "Name", value: "One" }] }, { id: "b", facts: [{ label: "Name", value: "Two" }] }], none: "None of these", stateWords: STATE_WORDS }));
  assert.ok(pick.lastIndexOf("None of these") > pick.lastIndexOf("Two"));
  assert.doesNotMatch(pick, /\schecked[\s=>]/u);
  const group = html(h(ConsentGroup, { legend: "g", choices: ["look", "change", "sensitive"].map((key) => ({ key, label: key, help: "h" })), stateWords: STATE_WORDS }));
  assert.equal([...group.matchAll(/type="checkbox"/gu)].length, 3);
  assert.doesNotMatch(group, /\schecked[\s=>]/u);
  assert.match(html(h(ConsentGroup, { legend: "g", choices: [{ key: "change", label: "c", help: "h", selected: true }], stateWords: STATE_WORDS })), /\schecked[\s=>]/u); // only a choice the person already made
});

test("AgentCard shows the enterprise's restrictions and the person's grants apart; ActivityRow has four states with words and icons", () => {
  const card = html(h(AgentCard, { state: "normal", stateWords: STATE_WORDS, words: { publisher: "By", looksAt: "Looks at", changesAlone: "Changes alone", limits: "Limits", expires: "Expires", lastActivity: "Last", enterprise: "Your enterprise", yours: "Yours", none: "Nothing" }, data: { name: "Agent", publisher: "Pub", looksAt: ["records"], changesAlone: [], limits: ["one at a time"], expires: "soon", lastActivity: "today", enterpriseRestrictions: ["no payments"], personGrants: ["look"] } }));
  assert.ok(card.indexOf("ds-apart") > 0 && card.indexOf("Your enterprise") > card.indexOf("ds-apart") && card.indexOf("Yours") > card.indexOf("Your enterprise"));
  const words = { waiting: "Waiting for you", progress: "In progress", done: "Done", notdone: "Not done" };
  for (const s of Object.keys(words)) { const row = html(h(ActivityRow, { state: s, label: "x", stateWord: words, href: "/x" })); assert.ok(row.includes(words[s]) && row.includes(`ds-icon-${s}`)); }
});

test("StateMessage: held, refused and unknown say what is waited for, repeat or not, and when; no send is ever offered", () => {
  const words = { heading: { held: "Held", refused: "Refused", unknown: "Unknown" }, waitingFor: "Waiting for", doNotRepeat: "Do not repeat this", mayRepeat: "You may repeat this", looksAgain: "Looks again" };
  const unknown = html(h(StateMessage, { words, data: { kind: "unknown", waitingFor: "the target's answer", repeat: false, looksAgain: "in a moment", next: { label: "Back", href: "/" } } }));
  assert.ok(unknown.includes("Do not repeat this") && unknown.includes("the target&#x27;s answer") && unknown.includes("Looks again"));
  assert.doesNotMatch(unknown, /<form|<button|type="submit"/u);
});

test("BrakeBar says its state in words for each of the four, counts without five digits, and a stop is always there", () => {
  const words = { on: "On", off: "Off", finishing: "Finishing ({n})", settled: "Settled ({n} held)" };
  for (const [status, say] of [["on", "On"], ["off", "Off"], ["finishing", "Finishing (3)"], ["settled", "Settled (2 held)"]]) {
    const out = html(h(BrakeBar, { status, count: status === "finishing" ? 3 : 2, label: "Brake", words, stopLabel: "Stop everything", stopHref: "/stop" }));
    assert.ok(out.includes(say) && out.includes("Stop everything") && out.includes(`ds-icon-brake-${status}`));
  }
  assert.equal(shown(12345), "9999+");
  assert.equal(withCount("{n} held", 123456), "9999+ held");
  assert.ok(render(real, SCREENS[0]).includes("Settled (1 held)"));
});

test("E48: under the alternate copy the fixed-by-safety items still hold, and the token pairs pass WCAG AA contrast", () => {
  const out = render(alt, SCREENS.find((e) => e.surface === "person"));
  assert.equal([...out.matchAll(/ds-button-equal/gu)].length, 2);
  assert.doesNotMatch(out, /\schecked[\s=>]|\sautofocus|<iframe/iu);
  const consoleOut = render(alt, SCREENS[0]);
  assert.ok(consoleOut.includes("Stop everything") && /Settled \(1 held\)/u.test(consoleOut.replace(/[«»]/gu, "")), "the stop and the brake bar words stay");
  const css = read("tokens.css");
  const hex = (n) => css.match(new RegExp(`--${n}:\\s*#([0-9A-Fa-f]{6})`, "u"))[1];
  const lum = (c) => { const v = [0, 2, 4].map((i) => parseInt(c.slice(i, i + 2), 16) / 255).map((x) => (x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4)); return 0.2126 * v[0] + 0.7152 * v[1] + 0.0722 * v[2]; };
  const ratio = (a, b) => { const [x, y] = [lum(hex(a)), lum(hex(b))].sort((p, q) => q - p); return (x + 0.05) / (y + 0.05); };
  for (const [fg, bg] of [["ink", "alabaster"], ["ink", "white"], ["faded", "alabaster"], ["faded", "white"], ["white", "ink"], ["white", "red"], ["green", "green-tint"], ["amber", "amber-tint"], ["red", "red-tint"], ["info", "info-tint"], ["ink", "pearl"]]) {
    assert.ok(ratio(fg, bg) >= 4.5, `${fg} on ${bg}: ${ratio(fg, bg).toFixed(2)}`);
  }
  assert.ok(ratio("stone", "white") >= 3, "the control border is a 3:1 border");
});

test("ReceiptLine, ActingForBanner and the parts that stand alone render their inputs", () => {
  assert.ok(html(h(ReceiptLine, { reference: "REC-4410", when: "today", label: "Receipt", href: "/r" })).includes("REC-4410"));
  assert.ok(html(h(ActingForBanner, { lead: "Acting for", reference: "u***12", href: "/p", leave: "Stop" })).includes("u***12"));
});

test("E42: the digit rule of the words check gives the verdict of every shared vector (the one of tools/contracts/digit_run.py and the Record guard)", () => {
  const file = JSON.parse(readFileSync(new URL("../../contracts/fixtures/digit_run_vectors.json", import.meta.url), "utf8"));
  assert.ok(file.vectors.length >= 100);
  for (const v of file.vectors) assert.equal(hasDigitRun(v.input), v.refused, v.name);
});
