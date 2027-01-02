// UI-08 slice 2 (REQ-UI-003, AGENT-13, AGENT-15; design note 7, 8 and 12): the page's view of console-capabilities.v1, console-mode-preview.v1, console-mode-change-result.v1,
// console-action-start.v1 and console-action-result.v1. The page shows only what the backend verified, in the backend's words, and decides nothing: each parser checks that a response is exactly
// its contract (closed object, every member, the enumerations, the digit-run rule of the free texts) before anything is drawn.
//
// DEBT: written by hand, as session.ts is, because tools/codegen/ts.json has no `console` audience yet (status/UI-08.md).

import { hasDigitRun } from "./digitrun.js";
import { parseHeldResult } from "./held.js";

export const MODES = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"] as const;
export type Mode = (typeof MODES)[number];
const SOURCES = ["PACK", "TIER", "POLICY", "EVIDENCE", "SIGNING_KEYS", "RECORD_ANCHORING", "KILL_SWITCH"] as const;
const EVIDENCE = ["NOT_NEEDED", "MISSING", "COMMITTED"] as const;
const QUAL = ["QUALIFIED", "EXPIRED", "MISSING"] as const;
const CAPS = ["PACK", "TIER", "POLICY"] as const;
const CHANGES = ["RAISE", "LOWER", "SIDEWAYS", "UNCHANGED"] as const;
const APPLIED_CHANGES = ["RAISE", "LOWER", "SIDEWAYS"] as const;
const PREVIEW_CODES = ["NOT_PERMITTED", "STEP_UP_REQUIRED", "STALE_VERSION", "KILL_SWITCH_ON", "GOVERNED_EVIDENCE_REQUIRED", "SEGMENT_UNSUPPORTED", "UNCHANGED", "INVALID_CONFIG"] as const;
const RESULT_CODES = ["NOT_PERMITTED", "CROSS_TENANT", "STEP_UP_REQUIRED", "STALE_VERSION", "KILL_SWITCH_ON", "GOVERNED_EVIDENCE_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST", "UNCHANGED", "INVALID_CONFIG", "SEGMENT_UNSUPPORTED"] as const;
const START_CODES = [...PREVIEW_CODES, "UNAVAILABLE", "NOT_WAITING", "REQUEST_EXPIRED", "NOT_SET_UP"] as const;
const HANDOFF_CODES = ["NOT_PERMITTED", "STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST", "INVALID_CONFIG", "HANDOFF_IN_SHADOW", "HANDOFF_NOT_OPENABLE", "NOT_FOUND"] as const;
const APPROVAL_CODES = ["NOT_PERMITTED", "STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST", "NOT_WAITING", "NOT_ELIGIBLE", "ANSWERED_BEFORE", "REQUEST_EXPIRED", "NOT_SET_UP", "EVIDENCE_REQUIRED", "NOT_FOUND"] as const;
const BRAKE_CODES = ["NOT_PERMITTED", "STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST", "INVALID_CONFIG"] as const;

const STAMP = /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$/u;
const CAPABILITY = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/u;
const LIST_VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const HTTP_URL = /^https?:\/\/[^\s]{1,2000}$/u;
const MAX_SAFE = 9007199254740991;

type Obj = Record<string, unknown>;
function isObject(v: unknown): v is Obj {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function closed(v: unknown, keys: readonly string[]): v is Obj {
  if (!isObject(v)) return false;
  const have = Object.keys(v);
  return have.length === keys.length && keys.every((k) => k in v);
}
function text(v: unknown, max: number): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= max && !hasDigitRun(v);
}
function stamp(v: unknown): v is string {
  return typeof v === "string" && STAMP.test(v);
}
function stampOrNull(v: unknown): v is string | null {
  return v === null || stamp(v);
}
function count(v: unknown, min: number): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= min && v <= MAX_SAFE;
}
function oneOf<T extends string>(v: unknown, allowed: readonly T[]): v is T {
  return typeof v === "string" && (allowed as readonly string[]).includes(v);
}
function listOf<T extends string>(v: unknown, allowed: readonly T[], max: number): v is T[] {
  return Array.isArray(v) && v.length <= max && v.every((x, i) => oneOf(x, allowed) && v.indexOf(x) === i);
}

export type Limit = { source: (typeof SOURCES)[number]; text: string };
export type HistoryItem = { version: number; mode: Mode; changedAt: string; changedBy: string };
export type Capability = {
  id: string;
  label: string;
  setting: { version: number; mode: Mode; notBefore: string | null; notAfter: string | null; changedAt: string | null; changedBy: string | null };
  effective: Mode;
  highest: { mode: Mode; limits: Limit[] };
  evidence: { status: (typeof EVIDENCE)[number]; text: string };
  connector: { label: string | null; qualification: (typeof QUAL)[number]; validUntil: string | null };
  history: HistoryItem[];
};
export type Capabilities = { asOf: string; killSwitchOn: boolean; items: Capability[] };

function parseItem(v: unknown): Capability | undefined {
  if (!closed(v, ["capability_id", "label", "setting", "effective_mode", "highest_allowed", "evidence", "connector", "history"])) return undefined;
  const s = v["setting"];
  const hi = v["highest_allowed"];
  const ev = v["evidence"];
  const co = v["connector"];
  const hist = v["history"];
  if (typeof v["capability_id"] !== "string" || !CAPABILITY.test(v["capability_id"]) || !text(v["label"], 80) || !oneOf(v["effective_mode"], MODES)) return undefined;
  if (!closed(s, ["config_version", "mode", "not_before", "not_after", "changed_at", "changed_by"]) || !count(s["config_version"], 0) || !oneOf(s["mode"], MODES)) return undefined;
  if (!stampOrNull(s["not_before"]) || !stampOrNull(s["not_after"]) || !stampOrNull(s["changed_at"]) || !(s["changed_by"] === null || text(s["changed_by"], 60))) return undefined;
  if (!closed(hi, ["mode", "limited_by"]) || !oneOf(hi["mode"], MODES) || !Array.isArray(hi["limited_by"]) || hi["limited_by"].length > SOURCES.length) return undefined;
  const limits: Limit[] = [];
  for (const l of hi["limited_by"]) {
    if (!closed(l, ["source", "text"]) || !oneOf(l["source"], SOURCES) || !text(l["text"], 200)) return undefined;
    limits.push({ source: l["source"], text: l["text"] });
  }
  if (!closed(ev, ["status", "text"]) || !oneOf(ev["status"], EVIDENCE) || !text(ev["text"], 200)) return undefined;
  if (!closed(co, ["connector_label", "qualification", "valid_until"]) || !(co["connector_label"] === null || text(co["connector_label"], 80)) || !oneOf(co["qualification"], QUAL) || !stampOrNull(co["valid_until"])) return undefined;
  if (!Array.isArray(hist) || hist.length > 100000) return undefined;
  const history: HistoryItem[] = [];
  for (const h of hist) {
    if (!closed(h, ["config_version", "mode", "changed_at", "changed_by"]) || !count(h["config_version"], 1) || !oneOf(h["mode"], MODES) || !stamp(h["changed_at"]) || !text(h["changed_by"], 60)) return undefined;
    history.push({ version: h["config_version"], mode: h["mode"], changedAt: h["changed_at"], changedBy: h["changed_by"] });
  }
  return {
    id: v["capability_id"], label: v["label"], effective: v["effective_mode"],
    setting: { version: s["config_version"], mode: s["mode"], notBefore: s["not_before"], notAfter: s["not_after"], changedAt: s["changed_at"], changedBy: s["changed_by"] },
    highest: { mode: hi["mode"], limits },
    evidence: { status: ev["status"], text: ev["text"] },
    connector: { label: co["connector_label"], qualification: co["qualification"], validUntil: co["valid_until"] },
    history,
  };
}

/** The capabilities of a response, or undefined when it is not exactly console-capabilities.v1. */
export function parseCapabilities(v: unknown): Capabilities | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "items"]) || v["schema_version"] !== "1.0" || !stamp(v["as_of"])) return undefined;
  if (typeof v["list_version"] !== "string" || !LIST_VERSION.test(v["list_version"])) return undefined;
  const ks = v["kill_switch"];
  if (!closed(ks, ["on", "since", "scoped_brakes"]) || typeof ks["on"] !== "boolean" || !stampOrNull(ks["since"]) || !count(ks["scoped_brakes"], 0)) return undefined;
  if (!Array.isArray(v["items"]) || v["items"].length > 100000) return undefined;
  const items: Capability[] = [];
  for (const raw of v["items"]) {
    const it = parseItem(raw);
    if (!it) return undefined;
    items.push(it);
  }
  return { asOf: v["as_of"], killSwitchOn: ks["on"], items };
}

export type Refusal = { code: string; text: string };
export type Preview = {
  asOf: string;
  capability: string;
  seen: number;
  before: { mode: Mode; effective: Mode };
  after: { mode: Mode; effective: Mode; cappedBy: (typeof CAPS)[number][] };
  change: (typeof CHANGES)[number];
  freshLogin: boolean;
  pending: { approvals: number; grants: number; text: string };
  refusal: Refusal | null;
};

function refusal(v: unknown, codes: readonly string[]): Refusal | null | undefined {
  if (v === null) return null;
  if (!closed(v, ["code", "text"]) || !oneOf(v["code"], codes) || !text(v["text"], 200)) return undefined;
  return { code: v["code"], text: v["text"] };
}

/** The preview of a response, or undefined when it is not exactly console-mode-preview.v1. */
export function parsePreview(v: unknown): Preview | undefined {
  if (!closed(v, ["schema_version", "as_of", "capability_id", "config_version_seen", "before", "after", "change", "fresh_login_required", "pending_work", "refusal"]) || v["schema_version"] !== "1.0") return undefined;
  const b = v["before"];
  const a = v["after"];
  const p = v["pending_work"];
  if (!stamp(v["as_of"]) || typeof v["capability_id"] !== "string" || !CAPABILITY.test(v["capability_id"]) || !count(v["config_version_seen"], 0) || !oneOf(v["change"], CHANGES) || typeof v["fresh_login_required"] !== "boolean") return undefined;
  if (!closed(b, ["mode", "effective_mode"]) || !oneOf(b["mode"], MODES) || !oneOf(b["effective_mode"], MODES)) return undefined;
  if (!closed(a, ["mode", "effective_mode", "capped_by"]) || !oneOf(a["mode"], MODES) || !oneOf(a["effective_mode"], MODES) || !listOf(a["capped_by"], CAPS, 3)) return undefined;
  if (!closed(p, ["approvals_waiting", "grants_unspent", "text"]) || !count(p["approvals_waiting"], 0) || !count(p["grants_unspent"], 0) || !text(p["text"], 200)) return undefined;
  const r = refusal(v["refusal"], PREVIEW_CODES);
  if (r === undefined) return undefined;
  return {
    asOf: v["as_of"], capability: v["capability_id"], seen: v["config_version_seen"], before: { mode: b["mode"], effective: b["effective_mode"] },
    after: { mode: a["mode"], effective: a["effective_mode"], cappedBy: a["capped_by"] }, change: v["change"], freshLogin: v["fresh_login_required"],
    pending: { approvals: p["approvals_waiting"], grants: p["grants_unspent"], text: p["text"] }, refusal: r,
  };
}

export type ModeResult = { kind: "mode"; applied: { version: number; change: string; effective: Mode } | null; refused: Refusal | null };
export type BrakeResult = { kind: "brake"; action: "brake.engage" | "brake.clear"; applied: boolean; text: string; refused: Refusal | null };
export type HandoffResult = { kind: "handoff"; result: "APPLIED" | "UNCHANGED" | "REFUSED"; text: string; refused: Refusal | null };
export type ApprovalResult = { kind: "approval"; result: "APPLIED" | "REFUSED"; text: string; refused: Refusal | null };
export type HeldDecisionResult = { kind: "held"; result: "RECORDED" | "REFUSED"; text: string; refused: Refusal | null };
export type ActionResult = ModeResult | BrakeResult | HandoffResult | ApprovalResult | HeldDecisionResult;

/** The result of a confirmation: console-mode-change-result.v1 for a mode change, console-action-result.v1 for a stop or a release. Anything else is undefined. */
export function parseResult(v: unknown): ActionResult | undefined {
  if (isObject(v) && "code" in v && !("kind" in v)) { // a decision on a held action, after the sign-in for it (console-held-result.v2, A2305)
    const r = parseHeldResult(v);
    return r === undefined ? undefined : { kind: "held", result: r.result, text: r.text, refused: r.code === null ? null : { code: r.code, text: r.text } };
  }
  if (isObject(v) && v["kind"] === "approval.answer") { // an approver's answer (slice 4): recorded by the core, or refused in words
    if (!closed(v, ["schema_version", "kind", "result", "text", "refused"]) || v["schema_version"] !== "1.0" || !oneOf(v["result"], ["APPLIED", "REFUSED"] as const) || !text(v["text"], 200)) return undefined;
    const r = refusal(v["refused"], APPROVAL_CODES);
    if (r === undefined || (v["result"] === "REFUSED") !== (r !== null)) return undefined;
    return { kind: "approval", result: v["result"], text: v["text"], refused: r };
  }
  if (isObject(v) && v["kind"] === "handoff.open") { // the opening of a handoff (A2024): applied, unchanged (it was opened before; nothing was written), or refused with a reason in words
    if (!closed(v, ["schema_version", "kind", "result", "text", "refused"]) || v["schema_version"] !== "1.0" || !oneOf(v["result"], ["APPLIED", "UNCHANGED", "REFUSED"] as const) || !text(v["text"], 200)) return undefined;
    const r = refusal(v["refused"], HANDOFF_CODES);
    if (r === undefined || (v["result"] === "REFUSED") !== (r !== null)) return undefined;
    return { kind: "handoff", result: v["result"], text: v["text"], refused: r };
  }
  if (isObject(v) && "kind" in v) {
    if (!closed(v, ["schema_version", "kind", "result", "text", "refused"]) || v["schema_version"] !== "1.0" || !oneOf(v["kind"], ["brake.engage", "brake.clear"] as const) || !oneOf(v["result"], ["APPLIED", "REFUSED"] as const) || !text(v["text"], 200)) return undefined;
    const r = refusal(v["refused"], BRAKE_CODES);
    if (r === undefined || (v["result"] === "APPLIED") !== (r === null)) return undefined;
    return { kind: "brake", action: v["kind"], applied: v["result"] === "APPLIED", text: v["text"], refused: r };
  }
  if (!closed(v, ["schema_version", "result", "applied", "refused"]) || v["schema_version"] !== "1.0" || !oneOf(v["result"], ["APPLIED", "REFUSED"] as const)) return undefined;
  const r = refusal(v["refused"], RESULT_CODES);
  if (r === undefined) return undefined;
  if (v["result"] === "REFUSED") return r !== null && v["applied"] === null ? { kind: "mode", applied: null, refused: r } : undefined;
  const a = v["applied"];
  if (r !== null || !closed(a, ["config_version", "change", "effective_mode", "capped_by"]) || !count(a["config_version"], 1) || !oneOf(a["change"], APPLIED_CHANGES) || !oneOf(a["effective_mode"], MODES) || !listOf(a["capped_by"], CAPS, 3)) return undefined;
  return { kind: "mode", applied: { version: a["config_version"], change: a["change"], effective: a["effective_mode"] }, refused: null };
}

export type Start = { redirect: string | null; fresh: boolean; refused: Refusal | null };

/** The answer to starting an action, or undefined when it is not exactly console-action-start.v1. */
export function parseStart(v: unknown): Start | undefined {
  if (!closed(v, ["schema_version", "result", "redirect_to", "fresh_login", "refused"]) || v["schema_version"] !== "1.0" || !oneOf(v["result"], ["REDIRECT", "REFUSED"] as const) || typeof v["fresh_login"] !== "boolean") return undefined;
  const r = refusal(v["refused"], START_CODES);
  if (r === undefined) return undefined;
  if (v["result"] === "REDIRECT") return typeof v["redirect_to"] === "string" && HTTP_URL.test(v["redirect_to"]) && r === null ? { redirect: v["redirect_to"], fresh: v["fresh_login"], refused: null } : undefined;
  return v["redirect_to"] === null && r !== null ? { redirect: null, fresh: v["fresh_login"], refused: r } : undefined;
}

const MODE_WORDS: Record<Mode, string> = { OFF: "Off", READ: "Read only", SHADOW: "Shadow", ASSISTED: "Assisted", GOVERNED: "Governed" };
const MODE_MEANING: Record<Mode, string> = {
  OFF: "Nothing is read and nothing is done.",
  READ: "Reads and explains. Decides nothing.",
  SHADOW: "Decides and records what it would have done. Sends nothing.",
  ASSISTED: "Acts only after a named approver approves each action.",
  GOVERNED: "Acts on its own, inside its limits.",
};
const CAP_WORDS: Record<(typeof CAPS)[number], string> = { PACK: "the pack", TIER: "the connector's qualification", POLICY: "Trust policy" };
const SOURCE_WORDS: Record<(typeof SOURCES)[number], string> = {
  PACK: "Pack", TIER: "Connector qualification", POLICY: "Policy", EVIDENCE: "Evidence", SIGNING_KEYS: "Signing keys", RECORD_ANCHORING: "Record anchoring", KILL_SWITCH: "Emergency stop",
};
const EVIDENCE_WORDS: Record<(typeof EVIDENCE)[number], string> = { NOT_NEEDED: "Not needed", MISSING: "Missing", COMMITTED: "In place" };
const QUAL_WORDS: Record<(typeof QUAL)[number], string> = { QUALIFIED: "Qualified", EXPIRED: "Expired", MISSING: "Not qualified" };

export const modeWord = (m: Mode): string => MODE_WORDS[m];
export const modeMeaning = (m: Mode): string => MODE_MEANING[m];
export const capWord = (c: (typeof CAPS)[number]): string => CAP_WORDS[c];
export const sourceWord = (s: Limit["source"]): string => SOURCE_WORDS[s];
export const evidenceWord = (e: Capability["evidence"]["status"]): string => EVIDENCE_WORDS[e];
export const qualWord = (q: Capability["connector"]["qualification"]): string => QUAL_WORDS[q];
export const changeWord = (c: Preview["change"]): string => ({ RAISE: "Raises the mode", LOWER: "Lowers the mode", SIDEWAYS: "Keeps the mode and changes its window", UNCHANGED: "Changes nothing" })[c];
