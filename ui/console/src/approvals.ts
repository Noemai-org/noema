// UI-08 slice 4 (REQ-UI-003, AGENT-13, AGENT-15, AGENT-21; A1901 item 4): the page's view of console-approvals-list.v1 and of approval-packet-view.v1. The page shows only what the backend verified, in the
// backend's words, and decides nothing: each parser checks that a response is exactly its contract before anything is drawn. An approval's state is one of nine words, and a sent action is never called
// verified. An amount is shown in the currency's own minor units in words, so no run of five digits is ever drawn (the digit-run rule holds for every text of the page).
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (session.ts). The contracts' own fixtures hold these parsers to the contracts (test/console-approvals-actions.test.mjs).
import { hasDigitRun } from "./digitrun.js";
import { closed, label, stamp } from "./session.js";

const MAX_SAFE = 9007199254740991;
const STATES = ["AWAITING_DECISION", "DECLINED", "EXPIRED", "APPROVED_CHECKING_AGAIN", "APPROVED_SENT", "APPROVED_VERIFIED", "APPROVED_REFUSED_CHANGED", "APPROVED_OUTCOME_UNKNOWN", "APPROVED_NOT_ACHIEVED"] as const;
export type ApprovalState = (typeof STATES)[number];
export type Money = { amount: number | string; currency: string };

export type Approval = {
  id: string;
  actionRef: string;
  capability: { code: string; label: string };
  summary: string;
  target: string;
  money: Money | null;
  requestedAt: string;
  expiresAt: string;
  state: ApprovalState;
  stateText: string;
  packetAvailable: boolean;
  /** True only while the request waits for a decision: the one state in which an answer can be given. */
  canAnswer: boolean;
};

export type ApprovalList = { asOf: string; items: Approval[]; nextCursor: string | null };

const WORDS: Record<ApprovalState, string> = {
  AWAITING_DECISION: "Waiting for your decision",
  DECLINED: "Declined",
  EXPIRED: "Expired before anyone answered",
  APPROVED_CHECKING_AGAIN: "Approved: Decurrent is checking again",
  APPROVED_SENT: "Approved: sent, waiting for the result check",
  APPROVED_VERIFIED: "Approved: done and verified",
  APPROVED_REFUSED_CHANGED: "Approved, then refused: something changed",
  APPROVED_OUTCOME_UNKNOWN: "Approved: the outcome is not known",
  APPROVED_NOT_ACHIEVED: "Approved: sent, but the result was not achieved",
};

/** The page's own words for a state (the backend sends its own text too; this is the fallback and the filter's labels). Never a code. */
export function approvalText(state: string): string {
  return (WORDS as Record<string, string>)[state] ?? "State not known";
}

const REQ = /^cfr_[0-9A-Za-z]{2,32}$/u;
const INV = /^inv_[0-9A-Za-z]{2,32}$/u;
const CAP = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/u;
const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const CURSOR = /^[A-Za-z0-9_-]{1,256}$/u;
const CURRENCY = /^[A-Z]{3}$/u;

function whole(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= MAX_SAFE;
}
function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v) && !/\p{Cc}/u.test(v);
}
function masked(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 60 && !hasDigitRun(v);
}

function moneyOf(v: unknown): Money | null | undefined {
  if (v === null) return null;
  if (!closed(v, ["amount_minor", "currency"]) || !whole(v["amount_minor"]) || typeof v["currency"] !== "string" || !CURRENCY.test(v["currency"])) return undefined;
  return { amount: v["amount_minor"], currency: v["currency"] };
}

/** An amount in words: groups of at most three digits, so no run of five digits is ever drawn; the unit is the currency's minor unit, never an exponent the page invented. */
export function moneyText(m: Money): string {
  let n = BigInt(m.amount);
  if (n === 0n) return `${m.currency} 0 minor units`;
  const parts: string[] = [];
  for (const [size, word] of [[1_000_000_000_000_000n, "quadrillion"], [1_000_000_000_000n, "trillion"], [1_000_000_000n, "billion"], [1_000_000n, "million"], [1_000n, "thousand"]] as const) {
    const q = n / size;
    if (q > 0n) parts.push(`${q.toString()} ${word}`);
    n %= size;
  }
  if (n > 0n) parts.push(n.toString());
  return `${m.currency} ${parts.join(" ")} minor units`;
}

function parseItem(v: unknown): Approval | undefined {
  if (!closed(v, ["confirmation_request_id", "action_ref", "capability", "summary", "target_masked", "money", "requested_at", "expires_at", "state", "state_text", "packet_available"])) return undefined;
  const cap = v["capability"];
  const state = STATES.find((s) => s === v["state"]);
  const money = moneyOf(v["money"]);
  const id = v["confirmation_request_id"];
  const actionRef = v["action_ref"];
  if (typeof id !== "string" || !REQ.test(id) || typeof actionRef !== "string" || !INV.test(actionRef) || !state || money === undefined) return undefined;
  if (!closed(cap, ["code", "label"]) || typeof cap["code"] !== "string" || !CAP.test(cap["code"]) || !label(cap["label"], 80)) return undefined;
  if (!plain(v["summary"]) || !masked(v["target_masked"]) || !stamp(v["requested_at"]) || !stamp(v["expires_at"]) || !label(v["state_text"], 80) || typeof v["packet_available"] !== "boolean") return undefined;
  return { id, actionRef, capability: { code: cap["code"], label: cap["label"] }, summary: v["summary"], target: v["target_masked"], money, requestedAt: v["requested_at"], expiresAt: v["expires_at"],
    state, stateText: v["state_text"], packetAvailable: v["packet_available"], canAnswer: state === "AWAITING_DECISION" };
}

/** The list of a response, or undefined when the response is not exactly console-approvals-list.v1. */
export function parseApprovalList(v: unknown): ApprovalList | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "items", "page"]) || v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"])) return undefined;
  const ks = v["kill_switch"];
  if (!closed(ks, ["on", "since", "scoped_brakes"]) || typeof ks["on"] !== "boolean" || !(ks["since"] === null || stamp(ks["since"])) || !whole(ks["scoped_brakes"])) return undefined;
  const page = v["page"];
  if (!Array.isArray(v["items"]) || !closed(page, ["returned", "next_cursor"]) || !whole(page["returned"]) || page["returned"] !== v["items"].length || !(page["next_cursor"] === null || (typeof page["next_cursor"] === "string" && CURSOR.test(page["next_cursor"])))) return undefined;
  const items: Approval[] = [];
  for (const raw of v["items"]) {
    const it = parseItem(raw);
    if (!it) return undefined;
    items.push(it);
  }
  return { asOf: v["as_of"], items, nextCursor: page["next_cursor"] };
}

export type Packet = {
  hashShown: false;
  capability: string;
  summary: string;
  target: string;
  total: Money;
  derivation: { label: string; op: "add" | "subtract"; part: Money }[];
  reason: string;
  slot: string;
  tier: string;
  signals: string[];
  delegation: string | null;
  onApprove: string;
  onDecline: string;
  expiresAt: string;
};

function coded(v: unknown, codes?: readonly string[]): string | undefined {
  return closed(v, ["code", "label"]) && typeof v["code"] === "string" && v["code"].length >= 1 && (codes === undefined || codes.includes(v["code"])) && label(v["label"], 80) ? v["label"] : undefined;
}
const TIERS = ["A", "B", "C"] as const;
const ACTORS = ["HUMAN", "SERVICE", "AGENT"] as const;

/** The packet view of a response (approval-packet-view.v1), or undefined. Only the labels are kept: no code and no hash is ever shown (PERD 40.1). */
export function parsePacketView(v: unknown): Packet | undefined {
  if (!closed(v, ["schema_version", "confirmation_request_id", "decision_id", "packet_hash", "action", "value", "eligibility", "safety", "next_step", "expires_at"]) || v["schema_version"] !== "1.0") return undefined;
  const a = v["action"];
  const value = v["value"];
  const el = v["eligibility"];
  const sf = v["safety"];
  const ns = v["next_step"];
  if (typeof v["confirmation_request_id"] !== "string" || !REQ.test(v["confirmation_request_id"]) || typeof v["packet_hash"] !== "string" || !stamp(v["expires_at"])) return undefined;
  if (!closed(a, ["capability", "summary", "target"]) || !plain(a["summary"]) || !masked(a["target"])) return undefined;
  const cap = coded(a["capability"]);
  if (!cap || !closed(value, ["total", "derivation"]) || !Array.isArray(value["derivation"]) || value["derivation"].length < 1) return undefined;
  const total = moneyOf(value["total"]);
  if (!total) return undefined;
  const derivation: Packet["derivation"] = [];
  for (const d of value["derivation"]) {
    if (!isDerivation(d)) return undefined;
    const part = moneyOf(d["part"]);
    if (!part || !label(d["label"], 80) || (d["op"] !== "add" && d["op"] !== "subtract")) return undefined;
    derivation.push({ label: d["label"], op: d["op"], part });
  }
  if (!closed(el, ["reason"]) || !closed(ns, ["on_approve", "on_decline"]) || !plain(ns["on_approve"]) || !plain(ns["on_decline"])) return undefined;
  const reason = coded(el["reason"]);
  if (!reason || !isSafety(sf)) return undefined;
  const slot = coded(sf["slot_status"]);
  const tier = coded(sf["connector_tier"], TIERS);
  if (!slot || !tier || !Array.isArray(sf["risk_signals"])) return undefined;
  const signals: string[] = [];
  for (const s of sf["risk_signals"]) {
    const l = coded(s);
    if (!l) return undefined;
    signals.push(l);
  }
  let delegation: string | null = null;
  if (sf["delegation"] !== undefined) {
    const d = sf["delegation"];
    if (!isObj(d) || !("actor_kind" in d)) return undefined;
    const kind = coded(d["actor_kind"], ACTORS);
    if (!kind) return undefined;
    delegation = kind;
  }
  return { hashShown: false, capability: cap, summary: a["summary"], target: a["target"], total, derivation, reason, slot, tier, signals, delegation, onApprove: ns["on_approve"], onDecline: ns["on_decline"], expiresAt: v["expires_at"] };
}

function isObj(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function isDerivation(v: unknown): v is Record<string, unknown> {
  return isObj(v) && ["label", "op", "part"].every((k) => k in v) && Object.keys(v).every((k) => ["label", "op", "part", "evidence_ref"].includes(k));
}
function isSafety(v: unknown): v is Record<string, unknown> {
  return isObj(v) && ["slot_status", "connector_tier", "risk_signals"].every((k) => k in v) && Object.keys(v).every((k) => ["slot_status", "connector_tier", "risk_signals", "delegation"].includes(k));
}

const MAX_BODY = 262144;
export type Loaded<T> = { status: "ok"; value: T } | { status: "signedOut" } | { status: "gone" } | { status: "failed" };

async function get<T>(f: typeof fetch, path: string, parse: (v: unknown) => T | undefined): Promise<Loaded<T>> {
  try {
    const res = await f(path, { credentials: "same-origin", cache: "no-store", headers: { "X-Noema-Background": "poll" } });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status === 404) return { status: "gone" };
    if (res.status !== 200) return { status: "failed" };
    const text = await res.text();
    const value = text.length > MAX_BODY ? undefined : parse(JSON.parse(text) as unknown);
    return value === undefined ? { status: "failed" } : { status: "ok", value };
  } catch {
    return { status: "failed" };
  }
}

export type ApprovalFilter = "WAITING" | "ALL";
export const loadApprovals = (f: typeof fetch, filter: ApprovalFilter, cursor: string | null): Promise<Loaded<ApprovalList>> => {
  const q = new URLSearchParams({ filter });
  if (cursor) q.set("cursor", cursor);
  return get(f, `/console/v1/approvals?${q.toString()}`, parseApprovalList);
};
export const loadPacket = (f: typeof fetch, id: string): Promise<Loaded<Packet>> => get(f, `/console/v1/approvals/${encodeURIComponent(id)}/packet`, parsePacketView);
