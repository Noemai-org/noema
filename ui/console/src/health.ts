// UI-08 console slice 6, screen 7 (REQ-UI-003, AGENT-13, AGENT-15, AGENT-21; A1901 to A1906; design note 8, docs/design/console-metrics.v1.json group health): the page's view of console-health.v1. The
// page shows only what the backend read from Noema's stored records, in its words, and decides nothing: each parser checks that a response is exactly its contract, rules included, before anything is
// drawn. A section with no source says `No source` and holds no number, time or row; an empty source says `No data`; neither is ever a zero (A1903). An acknowledged write is never called verified.
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (see session.ts). The contract's own fixtures hold this parser to the contract (test/console-health.test.mjs).
import { closed, label, stamp } from "./session.js";

const MAX_SAFE = 9007199254740991;
const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const METRIC_IDS = {
  connectors: "health.connectors", aiProviders: "health.ai_providers", voice: "health.voice_providers", delivery: "health.delivery_channels", verification: "health.record_verification",
  anchoring: "health.anchoring", keys: "health.key_status", alerts: "health.alerts",
} as const;

export type NoSource = { status: "NO_SOURCE"; text: string };
export type NoSourceSection = NoSource & { metricId: string; title: string; definition: string };
export type Chain = "OK" | "BREAK" | "ERROR";
export type AnchorOutcome = "OK" | "NO_ANCHORS" | "FINDINGS" | "NOT_CHECKED" | "ERROR";
/** The newest stored verification result of the Record's chain: what the verifier saw at a time. Never "current". */
export type Verification = { metricId: string; title: string; definition: string; text: string } & (
  | { status: "SHOWN"; verifiedAt: string; ageText: string; chain: Chain; eventsChecked: number }
  | { status: "NO_DATA"; verifiedAt: null; ageText: null; chain: null; eventsChecked: null });
export type Anchoring = { metricId: string; title: string; definition: string; text: string } & (
  | { status: "SHOWN"; anchor: AnchorOutcome; anchorsRead: number; findings: number; voided: number; newestMatchedAt: string | null }
  | { status: "NO_DATA"; anchor: null; anchorsRead: null; findings: null; voided: null; newestMatchedAt: null });
export type Qualification = "QUALIFIED" | "EXPIRED";
export type ConnectorRow = { connector: string; command: string; tier: "A" | "B" | "C"; qualification: Qualification; qualifiedAt: string; validUntil: string };
export type Connectors = {
  metricId: string; title: string; definition: string; status: "SHOWN" | "NO_DATA"; text: string; items: ConnectorRow[]; circuit: NoSource;
  lastAcknowledged: { status: "SHOWN"; at: string; text: string } | { status: "NO_DATA"; at: null; text: string };
};
export type Failovers = { status: "SHOWN"; total: number; latestAt: string; text: string } | { status: "NO_DATA"; total: null; latestAt: null; text: string };
export type AiProviders = { metricId: string; title: string; definition: string; availability: NoSource; failovers: Failovers };
export type KeyRow = { identity: string; active: { since: string; ageText: string } | null; retired: number; revoked: number };
export type Keys = { metricId: string; title: string; definition: string; status: "SHOWN" | "NO_DATA"; text: string; items: KeyRow[]; otherKeys: NoSource };

export type Health = {
  asOf: string;
  killSwitch: { on: boolean; since: string | null; scopedBrakes: number };
  connectors: Connectors;
  aiProviders: AiProviders;
  voice: NoSourceSection;
  delivery: NoSourceSection;
  verification: Verification;
  anchoring: Anchoring;
  keys: Keys;
  alerts: NoSourceSection;
};

function whole(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= MAX_SAFE;
}
function plain(v: unknown): v is string {
  return label(v, 200);
}

function head(v: Record<string, unknown>, id: string): { metricId: string; title: string; definition: string } | undefined {
  if (v["metric_id"] !== id || !label(v["title"], 80) || !plain(v["definition"])) return undefined;
  return { metricId: id, title: v["title"], definition: v["definition"] };
}

function note(v: unknown): NoSource | undefined {
  if (!closed(v, ["status", "source", "text"]) || v["status"] !== "NO_SOURCE" || v["source"] !== "NONE" || !plain(v["text"])) return undefined;
  return { status: "NO_SOURCE", text: v["text"] };
}

function noSourceSection(v: unknown, id: string): NoSourceSection | undefined {
  if (!closed(v, ["metric_id", "title", "definition", "status", "source", "text"])) return undefined;
  const hd = head(v, id);
  const n = note({ status: v["status"], source: v["source"], text: v["text"] });
  return hd && n ? { ...hd, ...n } : undefined;
}

const RECORD_HEAD = ["metric_id", "title", "definition", "status", "source", "text"];

function verification(v: unknown): Verification | undefined {
  if (!closed(v, [...RECORD_HEAD, "verified_at", "age", "chain", "events_checked"]) || v["source"] !== "STORED_RECORDS" || !plain(v["text"])) return undefined;
  const hd = head(v, METRIC_IDS.verification);
  if (!hd) return undefined;
  const base = { ...hd, text: v["text"] };
  const age = v["age"];
  const chain = v["chain"];
  if (v["status"] === "SHOWN" && stamp(v["verified_at"]) && closed(age, ["seconds", "text"]) && whole(age["seconds"]) && label(age["text"], 80) && (chain === "OK" || chain === "BREAK" || chain === "ERROR") && whole(v["events_checked"])) {
    return { ...base, status: "SHOWN", verifiedAt: v["verified_at"], ageText: age["text"], chain, eventsChecked: v["events_checked"] };
  }
  if (v["status"] === "NO_DATA" && v["verified_at"] === null && age === null && chain === null && v["events_checked"] === null) return { ...base, status: "NO_DATA", verifiedAt: null, ageText: null, chain: null, eventsChecked: null };
  return undefined;
}

function anchoring(v: unknown): Anchoring | undefined {
  if (!closed(v, [...RECORD_HEAD, "anchor", "anchors_read", "findings", "voided", "newest_matched_at"]) || v["source"] !== "STORED_RECORDS" || !plain(v["text"])) return undefined;
  const hd = head(v, METRIC_IDS.anchoring);
  if (!hd) return undefined;
  const base = { ...hd, text: v["text"] };
  const a = v["anchor"];
  const newest = v["newest_matched_at"];
  if (v["status"] === "SHOWN" && (a === "OK" || a === "NO_ANCHORS" || a === "FINDINGS" || a === "NOT_CHECKED" || a === "ERROR") && whole(v["anchors_read"]) && whole(v["findings"]) && whole(v["voided"]) && (newest === null || stamp(newest))) {
    return { ...base, status: "SHOWN", anchor: a, anchorsRead: v["anchors_read"], findings: v["findings"], voided: v["voided"], newestMatchedAt: newest };
  }
  if (v["status"] === "NO_DATA" && a === null && v["anchors_read"] === null && v["findings"] === null && v["voided"] === null && newest === null) return { ...base, status: "NO_DATA", anchor: null, anchorsRead: null, findings: null, voided: null, newestMatchedAt: null };
  return undefined;
}

function connectorRow(v: unknown): ConnectorRow | undefined {
  if (!closed(v, ["connector_label", "command_label", "tier", "qualification", "qualified_at", "valid_until"])) return undefined;
  const tier = v["tier"];
  const q = v["qualification"];
  if (!label(v["connector_label"], 80) || !label(v["command_label"], 80) || (tier !== "A" && tier !== "B" && tier !== "C") || (q !== "QUALIFIED" && q !== "EXPIRED") || !stamp(v["qualified_at"]) || !stamp(v["valid_until"])) return undefined;
  return { connector: v["connector_label"], command: v["command_label"], tier, qualification: q, qualifiedAt: v["qualified_at"], validUntil: v["valid_until"] };
}

function connectors(v: unknown): Connectors | undefined {
  if (!closed(v, ["metric_id", "title", "definition", "status", "source", "text", "items", "circuit", "last_acknowledged"])) return undefined;
  const hd = head(v, METRIC_IDS.connectors);
  const status = v["status"];
  const circuit = note(v["circuit"]);
  const ack = v["last_acknowledged"];
  if (!hd || (status !== "SHOWN" && status !== "NO_DATA") || v["source"] !== "STORED_RECORDS" || !plain(v["text"]) || !Array.isArray(v["items"]) || !circuit) return undefined;
  const items: ConnectorRow[] = [];
  for (const raw of v["items"]) {
    const row = connectorRow(raw);
    if (!row) return undefined;
    items.push(row);
  }
  if ((status === "SHOWN") !== (items.length > 0)) return undefined; // SHOWN has a row, NO_DATA has none
  if (!closed(ack, ["status", "at", "text"]) || !plain(ack["text"])) return undefined;
  let lastAcknowledged: Connectors["lastAcknowledged"];
  if (ack["status"] === "SHOWN" && stamp(ack["at"])) lastAcknowledged = { status: "SHOWN", at: ack["at"], text: ack["text"] };
  else if (ack["status"] === "NO_DATA" && ack["at"] === null) lastAcknowledged = { status: "NO_DATA", at: null, text: ack["text"] };
  else return undefined;
  return { ...hd, status, text: v["text"], items, circuit, lastAcknowledged };
}

function failovers(v: unknown): Failovers | undefined {
  if (!closed(v, ["status", "source", "recorded_total", "latest_at", "text"]) || v["source"] !== "STORED_RECORDS" || !plain(v["text"])) return undefined;
  const total = v["recorded_total"];
  if (v["status"] === "SHOWN" && typeof total === "number" && Number.isInteger(total) && total >= 1 && total <= MAX_SAFE && stamp(v["latest_at"])) {
    return { status: "SHOWN", total, latestAt: v["latest_at"], text: v["text"] }; // a count of at least 1: never a shown zero
  }
  if (v["status"] === "NO_DATA" && total === null && v["latest_at"] === null) return { status: "NO_DATA", total: null, latestAt: null, text: v["text"] };
  return undefined;
}

function aiProviders(v: unknown): AiProviders | undefined {
  if (!closed(v, ["metric_id", "title", "definition", "availability", "failovers"])) return undefined;
  const hd = head(v, METRIC_IDS.aiProviders);
  const availability = note(v["availability"]);
  const f = failovers(v["failovers"]);
  return hd && availability && f ? { ...hd, availability, failovers: f } : undefined;
}

function keyRow(v: unknown): KeyRow | undefined {
  if (!closed(v, ["identity_label", "state", "active_since", "age", "retired", "revoked"]) || !label(v["identity_label"], 80) || !whole(v["retired"]) || !whole(v["revoked"])) return undefined;
  if (v["state"] === "ACTIVE") {
    const age = v["age"];
    if (!stamp(v["active_since"]) || !closed(age, ["seconds", "text"]) || !whole(age["seconds"]) || !label(age["text"], 80)) return undefined;
    return { identity: v["identity_label"], active: { since: v["active_since"], ageText: age["text"] }, retired: v["retired"], revoked: v["revoked"] };
  }
  if (v["state"] === "NO_ACTIVE_KEY" && v["active_since"] === null && v["age"] === null) return { identity: v["identity_label"], active: null, retired: v["retired"], revoked: v["revoked"] };
  return undefined;
}

function keys(v: unknown): Keys | undefined {
  if (!closed(v, ["metric_id", "title", "definition", "status", "source", "text", "items", "other_keys"])) return undefined;
  const hd = head(v, METRIC_IDS.keys);
  const status = v["status"];
  const other = note(v["other_keys"]);
  if (!hd || (status !== "SHOWN" && status !== "NO_DATA") || v["source"] !== "STORED_RECORDS" || !plain(v["text"]) || !Array.isArray(v["items"]) || !other) return undefined;
  const items: KeyRow[] = [];
  for (const raw of v["items"]) {
    const row = keyRow(raw);
    if (!row) return undefined;
    items.push(row);
  }
  if ((status === "SHOWN") !== (items.length > 0)) return undefined;
  return { ...hd, status, text: v["text"], items, otherKeys: other };
}

/** The screen of a response, or undefined when the response is not exactly console-health.v1. */
export function parseHealth(v: unknown): Health | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "connectors", "ai_providers", "voice_providers", "delivery_channels", "record_verification", "anchoring", "keys", "alerts"])) return undefined;
  if (v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"])) return undefined;
  const ks = v["kill_switch"];
  if (!closed(ks, ["on", "since", "scoped_brakes"]) || typeof ks["on"] !== "boolean" || !(ks["since"] === null || stamp(ks["since"])) || !whole(ks["scoped_brakes"])) return undefined;
  const c = connectors(v["connectors"]);
  const ai = aiProviders(v["ai_providers"]);
  const voice = noSourceSection(v["voice_providers"], METRIC_IDS.voice);
  const delivery = noSourceSection(v["delivery_channels"], METRIC_IDS.delivery);
  const record = verification(v["record_verification"]);
  const anchors = anchoring(v["anchoring"]);
  const k = keys(v["keys"]);
  const alerts = noSourceSection(v["alerts"], METRIC_IDS.alerts);
  if (!c || !ai || !voice || !delivery || !record || !anchors || !k || !alerts) return undefined;
  return { asOf: v["as_of"], killSwitch: { on: ks["on"], since: ks["since"] as string | null, scopedBrakes: ks["scoped_brakes"] }, connectors: c, aiProviders: ai, voice, delivery, verification: record, anchoring: anchors, keys: k, alerts };
}

/** A count in words the page may show: never a run of five digits (AGENT-13), so a larger count is said as more than 9999. */
export function countText(n: number): string {
  return n > 9999 ? "More than 9999" : String(n);
}

export function qualificationWord(q: Qualification): string {
  return q === "QUALIFIED" ? "Qualified" : "Expired";
}

/** A time as the page shows it: the day and the clock in UTC. */
export function whenText(iso: string): string {
  return `${iso.slice(0, 10)} ${iso.slice(11, 19)} UTC`;
}

const MAX_BODY = 262144;

export type Loaded = { status: "ok"; value: Health } | { status: "signedOut" } | { status: "failed" };

/** Reads the screen. The page sends nothing else: no tenant, no filter, no page (the address holds no query). A background read is a poll, not a person's use. */
export async function loadHealth(f: typeof fetch, background: boolean): Promise<Loaded> {
  try {
    const res = await f("/console/v1/health", { credentials: "same-origin", cache: "no-store", headers: background ? { "X-Noema-Background": "poll" } : {} });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "failed" };
    const text = await res.text();
    if (text.length > MAX_BODY) return { status: "failed" };
    const value = parseHealth(JSON.parse(text) as unknown);
    return value ? { status: "ok", value } : { status: "failed" };
  } catch {
    return { status: "failed" };
  }
}
