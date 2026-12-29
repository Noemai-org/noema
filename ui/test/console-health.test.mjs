import test from "node:test";
import assert from "node:assert/strict";
import { readdirSync, readFileSync } from "node:fs";
import { countText, parseHealth, qualificationWord, whenText } from "../build/console/health.js";

// UI-08 console slice 6, screen 7 (REQ-UI-003, AGENT-13, AGENT-15, AGENT-21; A1903): the page's view of console-health.v1. The page shows only what the backend read, in its words. The hand written
// parser is held to the contract by the contract's own fixtures: every valid fixture parses, and every invalid one is no answer at all. A section with no source holds no number, time or row; an empty
// source says no data; neither is a zero. SYNTHETIC values.

const dir = (kind) => new URL(`../../contracts/fixtures/${kind}/console-health/`, import.meta.url);
const fixtures = (kind) => readdirSync(dir(kind)).filter((f) => f.endsWith(".json") && f !== "expectations.json").map((f) => [f, JSON.parse(readFileSync(new URL(f, dir(kind)), "utf8"))]);
const shown = () => JSON.parse(readFileSync(new URL("all_shown.json", dir("valid")), "utf8"));

test("every valid console-health fixture is read, and every invalid one is no answer", () => {
  const valid = fixtures("valid");
  assert.ok(valid.length >= 4);
  for (const [f, doc] of valid) assert.notEqual(parseHealth(doc), undefined, `${f} must parse`);
  const invalid = fixtures("invalid");
  assert.ok(invalid.length >= 40);
  for (const [f, doc] of invalid) assert.equal(parseHealth(doc), undefined, `${f} must not parse`);
});

test("a shown screen is read with its connectors, its failovers and its keys", () => {
  const h = parseHealth(shown());
  assert.equal(h.connectors.status, "SHOWN");
  assert.deepEqual(h.connectors.items[0], { connector: "bench-connector", command: "demo cap write", tier: "A", qualification: "QUALIFIED", qualifiedAt: "2026-12-20T08:00:00Z", validUntil: "2027-01-20T08:00:00Z" });
  assert.equal(h.connectors.lastAcknowledged.at, "2026-12-26T08:41:00Z");
  assert.equal(h.aiProviders.failovers.total, 3);
  assert.deepEqual(h.keys.items[0].active, { since: "2026-11-01T00:00:00Z", ageText: "53 days" });
  assert.equal(h.keys.otherKeys.status, "NO_SOURCE");
  assert.equal(h.connectors.circuit.status, "NO_SOURCE");
});

test("an empty source is no data with no number and no time, never a zero", () => {
  const h = parseHealth(JSON.parse(readFileSync(new URL("no_data.json", dir("valid")), "utf8")));
  assert.equal(h.connectors.status, "NO_DATA");
  assert.equal(h.connectors.items.length, 0);
  assert.equal(h.connectors.lastAcknowledged.at, null);
  assert.equal(h.aiProviders.failovers.total, null);
  assert.equal(h.aiProviders.failovers.latestAt, null);
  assert.equal(h.keys.status, "NO_DATA");
});

test("a key with no active key says so and shows no age", () => {
  const h = parseHealth(JSON.parse(readFileSync(new URL("revoked_key.json", dir("valid")), "utf8")));
  const none = h.keys.items.find((k) => k.identity === "Outcome");
  assert.equal(none.active, null);
  assert.equal(none.revoked, 1);
});

test("the rules the contract ties together hold in the page too", () => {
  const cases = {
    "a no-source section that carries a count": (d) => { d.alerts.count = 0; },
    "a no-source section that says no data": (d) => { d.alerts.status = "NO_DATA"; },
    "a no-source section that says shown": (d) => { d.anchoring.status = "SHOWN"; },
    "a failover count of zero that is shown": (d) => { d.ai_providers.failovers.recorded_total = 0; },
    "failovers shown with no time": (d) => { d.ai_providers.failovers.latest_at = null; },
    "no-data failovers with a count": (d) => { d.ai_providers.failovers.status = "NO_DATA"; },
    "shown connectors with no row": (d) => { d.connectors.items = []; },
    "no-data connectors with a row": (d) => { d.connectors.status = "NO_DATA"; },
    "a last acknowledged write that is shown with no time": (d) => { d.connectors.last_acknowledged.at = null; },
    "a circuit state that has a source": (d) => { d.connectors.circuit.status = "SHOWN"; },
    "an active key with no age": (d) => { d.keys.items[0].age = null; },
    "a key that is not active but has an age": (d) => { d.keys.items[0].state = "NO_ACTIVE_KEY"; },
    "a key id": (d) => { d.keys.items[0].key_id = "core-execution.ed25519.1"; },
    "a public key": (d) => { d.keys.items[0].public_key = "abc"; },
    "a section of another metric": (d) => { d.connectors.metric_id = "health.key_status"; },
    "a tier that is not A, B or C": (d) => { d.connectors.items[0].tier = "D"; },
    "a qualification that is not qualified or expired": (d) => { d.connectors.items[0].qualification = "VERIFIED"; },
    "a run of five digits in a label": (d) => { d.connectors.items[0].connector_label = "conn 12345"; },
    "a run of five digits, grouped, in the text": (d) => { d.connectors.text = "Seen 1234 5678 9012"; },
    "a negative age": (d) => { d.keys.items[0].age.seconds = -1; },
    "a member nobody defined": (d) => { d.token = "x"; },
    "a missing section": (d) => { delete d.alerts; },
    "an unknown schema version": (d) => { d.schema_version = "2.0"; },
  };
  for (const [name, mutate] of Object.entries(cases)) {
    const doc = shown();
    mutate(doc);
    assert.equal(parseHealth(doc), undefined, name);
  }
});

test("a count is said without a run of five digits, and the words of a qualification and a time are plain", () => {
  assert.equal(countText(3), "3");
  assert.equal(countText(9999), "9999");
  assert.equal(countText(10000), "More than 9999");
  assert.equal(countText(9007199254740991), "More than 9999");
  assert.equal(qualificationWord("QUALIFIED"), "Qualified");
  assert.equal(qualificationWord("EXPIRED"), "Expired");
  assert.equal(whenText("2026-12-26T08:41:00Z"), "2026-12-26 08:41:00 UTC");
});

// UI-08 console health, the Record's two sections (REQ-UI-003, REQ-AUD-005; A1903; health.record_verification, health.anchoring): a stored result is read as it is said, a missing one is no data, and a result
// that contradicts itself is no answer. The page never says the Record is current.
const doc = (name) => JSON.parse(readFileSync(new URL(`${name}.json`, dir("valid")), "utf8"));

test("a stored verification result is read with its time, its age, its chain and its anchors", () => {
  const h = parseHealth(doc("record_verified"));
  assert.equal(h.verification.status, "SHOWN");
  assert.equal(h.verification.verifiedAt, "2026-12-26T08:00:00Z");
  assert.equal(h.verification.ageText, "1 hour");
  assert.equal(h.verification.chain, "OK");
  assert.equal(h.verification.eventsChecked, 100);
  assert.equal(h.anchoring.status, "SHOWN");
  assert.equal(h.anchoring.anchor, "OK");
  assert.equal(h.anchoring.anchorsRead, 3);
  assert.equal(h.anchoring.findings, 0);
  assert.equal(h.anchoring.newestMatchedAt, "2026-12-26T07:30:00Z");
});

test("a break and a finding are read as they are, and no anchor matched is no time", () => {
  const h = parseHealth(doc("record_break"));
  assert.equal(h.verification.chain, "BREAK");
  assert.equal(h.anchoring.anchor, "FINDINGS");
  assert.equal(h.anchoring.findings, 2);
  assert.equal(h.anchoring.newestMatchedAt, null);
});

test("no stored result is no data with nothing in it, never a zero", () => {
  const h = parseHealth(doc("no_data"));
  assert.equal(h.verification.status, "NO_DATA");
  assert.equal(h.verification.chain, null);
  assert.equal(h.verification.eventsChecked, null);
  assert.equal(h.anchoring.status, "NO_DATA");
  assert.equal(h.anchoring.anchorsRead, null);
  assert.equal(h.anchoring.findings, null);
});

test("a Record section that contradicts itself is no answer", () => {
  const cases = {
    "shown without a time": (d) => { d.record_verification.verified_at = null; },
    "no data with a chain": (d) => { d.record_verification.status = "NO_DATA"; },
    "a chain word nobody defined": (d) => { d.record_verification.chain = "CURRENT"; },
    "a negative event count": (d) => { d.record_verification.events_checked = -1; },
    "an age that is not a duration": (d) => { d.record_verification.age = { seconds: -1, text: "1 hour" }; },
    "anchors shown without a count": (d) => { d.anchoring.anchors_read = null; },
    "no data with findings": (d) => { d.anchoring.status = "NO_DATA"; },
    "no source for a section that has one": (d) => { d.anchoring.source = "NONE"; },
    "an extra member": (d) => { d.anchoring.sequence = 7; },
    "anchors shown without a voided count": (d) => { d.anchoring.voided = null; },
    "no data with a voided count": (d) => { d.anchoring.status = "NO_DATA"; d.anchoring.anchor = null; d.anchoring.anchors_read = null; d.anchoring.findings = null; d.anchoring.newest_matched_at = null; d.anchoring.voided = 2; },
    "a negative voided count": (d) => { d.anchoring.voided = -1; },
  };
  for (const [name, mutate] of Object.entries(cases)) {
    const d = doc("record_verified");
    mutate(d);
    assert.equal(parseHealth(d), undefined, name);
  }
});

test("the voided count of a correction is read as a number when a result is stored and is null with no result, never a zero", () => {
  const voided = parseHealth(JSON.parse(readFileSync(new URL("anchors_voided.json", dir("valid")), "utf8")));
  assert.equal(voided.anchoring.voided, 2);
  assert.equal(voided.anchoring.findings, 0);
  assert.equal(parseHealth(shown()).anchoring.voided, null);
  const none = parseHealth(JSON.parse(readFileSync(new URL("no_data.json", dir("valid")), "utf8")));
  assert.equal(none.anchoring.voided, null);
});
