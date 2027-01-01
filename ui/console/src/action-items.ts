// UI-08 slice 4 (REQ-UI-003, AGENT-13, AGENT-15, AGENT-21; A1901 item 6): the page's view of console-actions-list.v1 and console-action-detail.v1. An action is nine stages in a fixed order, each in the backend's words; an
// unknown outcome is never drawn as done; an open action is never drawn as a failure. Written by hand (see approvals.ts DEBT) and held to the contracts by their own fixtures.
import { hasDigitRun } from "./digitrun.js";
import { closed, label, stamp } from "./session.js";

export const STAGE_ORDER = ["REQUEST", "UNDERSTANDING", "EVIDENCE", "DECISION", "APPROVAL", "GRANT", "ACTION", "OUTCOME", "PROOF"] as const;
const STAGE_STATES = ["DONE", "NOT_REACHED", "NOT_APPLICABLE", "UNKNOWN", "FAILED"] as const;
export const STATUSES = ["IN_PROGRESS", "WAITING_FOR_A_PERSON", "VERIFIED_RESOLVED", "HANDED_OFF", "REFUSED", "NOT_ACHIEVED", "OUTCOME_UNKNOWN", "EXPIRED", "ANSWERED_NO_ACTION"] as const;
export type Status = (typeof STATUSES)[number];
const MODES = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"] as const;
const MAX_SAFE = 9007199254740991;

const STATUS_WORDS: Record<Status, string> = {
  IN_PROGRESS: "In progress", WAITING_FOR_A_PERSON: "Waiting for a person", VERIFIED_RESOLVED: "Resolved and verified", HANDED_OFF: "Handed to a person", REFUSED: "Refused",
  NOT_ACHIEVED: "Sent, but the result was not achieved", OUTCOME_UNKNOWN: "The outcome is not known", EXPIRED: "Expired", ANSWERED_NO_ACTION: "Answered, no action needed",
};
/** The words of a status for the filter; never a code. */
export function statusText(s: string): string {
  return (STATUS_WORDS as Record<string, string>)[s] ?? "Status not known";
}

export type ActionItem = {
  ref: string;
  startedAt: string;
  status: Status;
  statusText: string;
  capability: { code: string; label: string } | null;
  target: string | null;
  mode: string | null;
  channel: string | null;
};
export type ActionItemList = { asOf: string; items: ActionItem[]; nextCursor: string | null };

const INV = /^inv_[0-9A-Za-z]{2,32}$/u;
const CAP = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/u;
const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const CURSOR = /^[A-Za-z0-9_-]{1,256}$/u;

function whole(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= MAX_SAFE;
}
function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v) && !/\p{Cc}/u.test(v);
}

function parseKill(ks: unknown): boolean {
  return closed(ks, ["on", "since", "scoped_brakes"]) && typeof ks["on"] === "boolean" && (ks["since"] === null || stamp(ks["since"])) && whole(ks["scoped_brakes"]);
}

function parseItem(v: unknown): ActionItem | undefined {
  if (!closed(v, ["action_ref", "started_at", "status", "status_text", "capability", "target_masked", "mode", "input_channel"])) return undefined;
  const status = STATUSES.find((s) => s === v["status"]);
  const cap = v["capability"];
  const mode = v["mode"];
  const ch = v["input_channel"];
  if (typeof v["action_ref"] !== "string" || !INV.test(v["action_ref"]) || !stamp(v["started_at"]) || !status || !label(v["status_text"], 80)) return undefined;
  let capability: ActionItem["capability"] = null;
  if (cap !== null) {
    if (!closed(cap, ["code", "label"]) || typeof cap["code"] !== "string" || !CAP.test(cap["code"]) || !label(cap["label"], 80)) return undefined;
    capability = { code: cap["code"], label: cap["label"] };
  }
  const t = v["target_masked"];
  if (!(t === null || (typeof t === "string" && t.length >= 1 && t.length <= 60 && !hasDigitRun(t)))) return undefined;
  if (!(mode === null || (typeof mode === "string" && (MODES as readonly string[]).includes(mode)))) return undefined;
  if (!(ch === null || ch === "text" || ch === "voice")) return undefined;
  return { ref: v["action_ref"], startedAt: v["started_at"], status, statusText: v["status_text"], capability, target: t, mode, channel: ch };
}

/** The list of a response, or undefined when the response is not exactly console-actions-list.v1. */
export function parseActionItemList(v: unknown): ActionItemList | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "items", "page"]) || v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"]) || !parseKill(v["kill_switch"])) return undefined;
  const page = v["page"];
  if (!Array.isArray(v["items"]) || !closed(page, ["returned", "next_cursor"]) || !whole(page["returned"]) || page["returned"] !== v["items"].length || !(page["next_cursor"] === null || (typeof page["next_cursor"] === "string" && CURSOR.test(page["next_cursor"])))) return undefined;
  const items: ActionItem[] = [];
  for (const raw of v["items"]) {
    const it = parseItem(raw);
    if (!it) return undefined;
    items.push(it);
  }
  return { asOf: v["as_of"], items, nextCursor: page["next_cursor"] };
}

export type Stage = { kind: (typeof STAGE_ORDER)[number]; state: (typeof STAGE_STATES)[number]; at: string | null; text: string; facts: { label: string; value: string }[] };
export type ActionItemDetail = { asOf: string; ref: string; status: Status; statusText: string; stages: Stage[]; checkAgain: boolean; fullRecord: boolean };

function parseStage(v: unknown, index: number): Stage | undefined {
  if (!closed(v, ["kind", "state", "at", "text", "facts"]) || v["kind"] !== STAGE_ORDER[index]) return undefined;
  const state = STAGE_STATES.find((s) => s === v["state"]);
  if (!state || !(v["at"] === null || stamp(v["at"])) || !plain(v["text"]) || !Array.isArray(v["facts"])) return undefined;
  if (state === "DONE" && v["at"] === null && v["kind"] !== "PROOF") return undefined;
  const facts: Stage["facts"] = [];
  for (const f of v["facts"]) {
    if (!closed(f, ["label", "value_masked"]) || !label(f["label"], 80) || typeof f["value_masked"] !== "string" || f["value_masked"].length < 1 || f["value_masked"].length > 60 || hasDigitRun(f["value_masked"])) return undefined;
    facts.push({ label: f["label"], value: f["value_masked"] });
  }
  return { kind: STAGE_ORDER[index] as Stage["kind"], state, at: v["at"], text: v["text"], facts };
}

/** One action of a response, or undefined when it is not exactly console-action-detail.v1: nine stages in the fixed order. */
export function parseActionItem(v: unknown): ActionItemDetail | undefined {
  if (!closed(v, ["schema_version", "as_of", "action_ref", "status", "status_text", "kill_switch", "stages", "check_again", "full_record_available"]) || v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || !parseKill(v["kill_switch"])) return undefined;
  const status = STATUSES.find((s) => s === v["status"]);
  if (typeof v["action_ref"] !== "string" || !INV.test(v["action_ref"]) || !status || !label(v["status_text"], 80) || typeof v["check_again"] !== "boolean" || typeof v["full_record_available"] !== "boolean") return undefined;
  if (!Array.isArray(v["stages"]) || v["stages"].length !== STAGE_ORDER.length) return undefined;
  const stages: Stage[] = [];
  for (let i = 0; i < STAGE_ORDER.length; i++) {
    const s = parseStage(v["stages"][i], i);
    if (!s) return undefined;
    stages.push(s);
  }
  return { asOf: v["as_of"], ref: v["action_ref"], status, statusText: v["status_text"], stages, checkAgain: v["check_again"], fullRecord: v["full_record_available"] };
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

export type ActionItemQuery = { state: string; reference: string; capability: string; from: string; to: string };
export const EMPTY_QUERY: ActionItemQuery = { state: "", reference: "", capability: "", from: "", to: "" };

/** The address of a search: only the fields the person filled in, each one the backend checks again. */
export function actionItemQueryString(q: ActionItemQuery, cursor: string | null): string {
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== "") p.set(k, v);
  if (cursor) p.set("cursor", cursor);
  const s = p.toString();
  return s ? `?${s}` : "";
}
export const loadActionItems = (f: typeof fetch, q: ActionItemQuery, cursor: string | null): Promise<Loaded<ActionItemList>> => get(f, `/console/v1/actions${actionItemQueryString(q, cursor)}`, parseActionItemList);
export const loadActionItem = (f: typeof fetch, ref: string): Promise<Loaded<ActionItemDetail>> => get(f, `/console/v1/actions/${encodeURIComponent(ref)}`, parseActionItem);
