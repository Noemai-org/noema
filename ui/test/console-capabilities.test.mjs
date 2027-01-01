import test from "node:test";
import assert from "node:assert/strict";
import { parseCapabilities, parsePreview, parseResult, parseStart, modeWord, modeMeaning, MODES } from "../build/console/capabilities.js";

// UI-08 slice 2 (REQ-UI-003, AGENT-13; design note 7 and 8): the page shows only what the backend verified. Each parser is closed: a response that is not exactly its contract is nothing. SYNTHETIC values.

const item = () => ({
  capability_id: "tst.cap.example_write", label: "Example write",
  setting: { config_version: 3, mode: "SHADOW", not_before: null, not_after: null, changed_at: "2026-12-24T08:00:00Z", changed_by: "You" },
  effective_mode: "SHADOW",
  highest_allowed: { mode: "ASSISTED", limited_by: [{ source: "TIER", text: "The connector's qualification allows at most ASSISTED." }] },
  evidence: { status: "NOT_NEEDED", text: "A synthetic tenant needs no evidence record." },
  connector: { connector_label: "synthetic-conn", qualification: "QUALIFIED", valid_until: "2027-01-01T00:00:00Z" },
  history: [{ config_version: 2, mode: "OFF", changed_at: "2026-12-23T08:00:00Z", changed_by: "Operator ••••ab12" }],
});
const caps = () => ({ schema_version: "1.0", as_of: "2026-12-24T09:00:00Z", list_version: "abcdefghabcdefgh", kill_switch: { on: false, since: null, scoped_brakes: 0 }, items: [item()] });

test("a response that is console-capabilities.v1 is shown as it is", () => {
  const c = parseCapabilities(caps());
  assert.equal(c?.items.length, 1);
  assert.equal(c?.items[0].setting.version, 3);
  assert.equal(c?.items[0].highest.limits[0].source, "TIER");
  assert.equal(c?.items[0].history[0].changedBy, "Operator ••••ab12");
  assert.equal(c?.killSwitchOn, false);
});

test("anything else is no capabilities", () => {
  const mutate = (f) => { const c = caps(); f(c); return c; };
  const bad = [
    null, [], {}, "x",
    mutate((c) => { c.extra = 1; }),
    mutate((c) => { c.schema_version = "2.0"; }),
    mutate((c) => { delete c.items; }),
    mutate((c) => { c.items[0].extra = 1; }),
    mutate((c) => { c.items[0].capability_id = "NOT A CAP"; }),
    mutate((c) => { c.items[0].label = "Account 12345678"; }),
    mutate((c) => { c.items[0].setting.mode = "TURBO"; }),
    mutate((c) => { c.items[0].setting.config_version = -1; }),
    mutate((c) => { c.items[0].effective_mode = "WAIVED"; }),
    mutate((c) => { c.items[0].highest_allowed.limited_by[0].source = "WHIM"; }),
    mutate((c) => { c.items[0].evidence.status = "WAIVED"; }),
    mutate((c) => { c.items[0].connector.qualification = "TRUSTED"; }),
    mutate((c) => { c.items[0].connector.valid_until = "later"; }),
    mutate((c) => { c.items[0].history[0].changed_by = ""; }),
    mutate((c) => { c.items[0].history[0].token = "x"; }),
    mutate((c) => { c.list_version = "has space"; }),
    mutate((c) => { c.kill_switch.on = "yes"; }),
  ];
  for (const b of bad) assert.equal(parseCapabilities(b), undefined, JSON.stringify(b));
});

const preview = () => ({
  schema_version: "1.0", as_of: "2026-12-24T09:00:00Z", capability_id: "tst.cap.example_write", config_version_seen: 3, before: { mode: "SHADOW", effective_mode: "SHADOW" },
  after: { mode: "ASSISTED", effective_mode: "SHADOW", capped_by: ["TIER"] }, change: "RAISE", fresh_login_required: true,
  pending_work: { approvals_waiting: 2, grants_unspent: 1, text: "Work already waiting is not changed by a raise." }, refusal: null,
});

test("a preview is the backend's dry run and nothing else", () => {
  const p = parsePreview(preview());
  assert.equal(p?.freshLogin, true);
  assert.equal(p?.after.cappedBy[0], "TIER");
  assert.equal(p?.pending.approvals, 2);
  const refused = { ...preview(), refusal: { code: "KILL_SWITCH_ON", text: "The kill switch is on, so a mode cannot be raised. A person must release it first." } };
  assert.equal(parsePreview(refused)?.refusal?.code, "KILL_SWITCH_ON");
  for (const b of [null, {}, { ...preview(), extra: 1 }, { ...preview(), change: "SIDEWAYS2" }, { ...preview(), refusal: { code: "PERSON_REQUIRED", text: "x" } }, { ...preview(), after: { mode: "ASSISTED", effective_mode: "SHADOW", capped_by: ["TIER", "TIER"] } },
    { ...preview(), pending_work: { approvals_waiting: -1, grants_unspent: 0, text: "x" } }, { ...preview(), config_version_seen: 1.5 }]) assert.equal(parsePreview(b), undefined, JSON.stringify(b));
});

test("a result is a mode change's or a stop's, and an applied result has no refusal and a refused one has", () => {
  const applied = { schema_version: "1.0", result: "APPLIED", applied: { config_version: 4, change: "LOWER", effective_mode: "SHADOW", capped_by: [] }, refused: null };
  assert.deepEqual(parseResult(applied), { kind: "mode", applied: { version: 4, change: "LOWER", effective: "SHADOW" }, refused: null });
  const refused = { schema_version: "1.0", result: "REFUSED", applied: null, refused: { code: "STALE_VERSION", text: "The setting changed since you opened it." } };
  assert.equal(parseResult(refused)?.refused?.code, "STALE_VERSION");
  const brake = { schema_version: "1.0", kind: "brake.engage", result: "APPLIED", text: "Decurrent is stopped.", refused: null };
  assert.equal(parseResult(brake)?.kind, "brake");
  assert.equal(parseResult({ ...brake, result: "REFUSED", refused: { code: "TOKEN_REPLAYED", text: "This sign-in was already used. Nothing was changed." } })?.refused?.code, "TOKEN_REPLAYED");
  for (const b of [null, {}, { ...applied, refused: refused.refused }, { ...refused, applied: applied.applied }, { ...brake, refused: refused.refused }, { ...brake, result: "REFUSED" }, { ...brake, kind: "mode.change" },
    { ...brake, text: "Account 12345678" }, { ...applied, extra: 1 }, { ...refused, refused: { code: "PERSON_REQUIRED", text: "x" } }]) assert.equal(parseResult(b), undefined, JSON.stringify(b));
});

test("a start is a redirect or a refusal, and a redirect is to an address", () => {
  const go = { schema_version: "1.0", result: "REDIRECT", redirect_to: "https://idp.example.invalid/authorize?x=1", fresh_login: true, refused: null };
  assert.equal(parseStart(go)?.redirect, "https://idp.example.invalid/authorize?x=1");
  const no = { schema_version: "1.0", result: "REFUSED", redirect_to: null, fresh_login: false, refused: { code: "UNAVAILABLE", text: "We could not reach Decurrent's control service. Nothing was changed." } };
  assert.equal(parseStart(no)?.refused?.code, "UNAVAILABLE");
  for (const b of [null, {}, { ...go, redirect_to: "javascript:alert(1)" }, { ...go, redirect_to: null }, { ...go, refused: no.refused }, { ...no, redirect_to: "https://x.invalid/" }, { ...no, refused: null }, { ...go, token: "x" }]) assert.equal(parseStart(b), undefined, JSON.stringify(b));
});

test("every mode has a plain word and a plain meaning, with no code in either", () => {
  for (const m of MODES) {
    assert.match(modeWord(m), /^[A-Z][a-z]+( [a-z]+)*$/u);
    assert.match(modeMeaning(m), /^[A-Z][^_]*\.$/u);
  }
});

// A2145: a figure with no source shows "no data source yet", never a value.
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Item } from "../build/console/capabilities-view.js";
import { Switch } from "../build/console/shell.js";

test("A2145: a last-change time or author the backend did not send shows no data source yet, never a made-up value", () => {
  const render = (edit) => {
    const raw = caps(); edit(raw.items[0]);
    const cap = parseCapabilities(raw).items[0];
    return renderToStaticMarkup(createElement(Item, { f: fetch, csrf: "x", cap, canChange: false, ksOn: false }));
  };
  assert.match(render((i) => { i.setting.changed_at = null; }), /no data source yet/);
  assert.match(render((i) => { i.setting.changed_by = null; }), /by no data source yet/);
  assert.doesNotMatch(render((i) => { i.setting.changed_by = null; }), /an operator/);
  assert.match(render((i) => { i.setting.config_version = 0; i.setting.changed_at = null; i.setting.changed_by = null; }), /Last changed<\/dt><dd>Never/);
  assert.doesNotMatch(render(() => {}), /no data source yet/);
});

test("A2145: an emergency stop that is on but has no start time says no data source yet", () => {
  const session = (since) => ({ killSwitch: { on: true, since, scopedBrakes: 0 }, actions: [] });
  const html = renderToStaticMarkup(createElement(Switch, { s: session(null), f: fetch, csrf: "x" }));
  assert.match(html, /Turned on at: no data source yet/);
});

// EL on noema#1685 (AGENT-13): the page's text guard is the shared digit-run rule, so a grouped card number is no label, no limit text, no evidence text and no history name. SYNTHETIC.
test("a grouped card number is no text of a capability", () => {
  const mutate = (f) => { const c = caps(); f(c); return c; };
  for (const grouped of ["4111 1111 1111 1111", "4111-1111-1111-1111", "Paid 4111_1111_1111_1111"]) {
    for (const f of [
      (c) => { c.items[0].label = grouped; },
      (c) => { c.items[0].evidence.text = grouped; },
      (c) => { c.items[0].highest_allowed.limited_by[0].text = grouped; },
      (c) => { c.items[0].history[0].changed_by = grouped; },
      (c) => { c.items[0].connector.connector_label = grouped; },
    ]) assert.equal(parseCapabilities(mutate(f)), undefined, grouped);
  }
});
