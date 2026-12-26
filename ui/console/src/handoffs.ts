// UI-08 slice 3 (REQ-UI-003, AGENT-13, AGENT-15; A1891, A1905, A2021, A2043 to A2050): the page's view of console-handoff-list.v1 and of the list (the answers of an action are read in capabilities.ts, one mechanism for every action: A2021). The
// page shows only what the backend verified, in the backend's words, and decides nothing: each parser checks that a response is exactly its contract, rules included, before anything is drawn. A handoff is
// Waiting to be opened or Opened with its age and its reason; a target that is not confirmed says so and holds no reference; there is no member for a channel, a queue, an assignee or a priority.
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (see session.ts). The contracts' own fixtures hold these parsers to the contracts (test/console-handoffs.test.mjs).
import { hasDigitRun } from "./digitrun.js";
import { closed, label, stamp } from "./session.js";

const MAX_SAFE = 9007199254740991;
const MODES = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"] as const;
const STATES = ["WAITING_TO_BE_OPENED", "OPENED", "HANDED_OVER", "WOULD_HAVE_SHADOW", "NOT_HANDED_OFF"] as const;
const NOT_CONFIRMED = "not confirmed";

export type HandoffState = (typeof STATES)[number];
export type Filter = "UNOPENED" | "ALL";

export type HandoffItem = {
  ref: string;
  actionRef: string | null;
  createdAt: string;
  ageSeconds: number;
  ageText: string;
  mode: string | null;
  state: HandoffState;
  stateText: string;
  reason: string | null;
  /** The masked reference when the target is confirmed, otherwise the words `not confirmed`. */
  target: { confirmed: boolean; text: string };
  canOpen: boolean;
  opened: { at: string; by: string } | null;
};

export type HandoffList = {
  asOf: string;
  filter: Filter;
  waiting: number;
  items: HandoffItem[];
  nextCursor: string | null;
};

function whole(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 0 && v <= MAX_SAFE;
}
function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v);
}
function masked(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 60 && !hasDigitRun(v);
}
const REF = /^hof_[0-9A-Za-z]{2,32}$/u;
const INV = /^inv_[0-9A-Za-z]{2,32}$/u;
const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const CURSOR = /^[A-Za-z0-9_-]{1,256}$/u;

function openedOf(v: unknown): { at: string; by: string } | null | undefined {
  if (v === null) return null;
  if (!closed(v, ["at", "by"]) || !stamp(v["at"]) || !label(v["by"], 60)) return undefined;
  return { at: v["at"], by: v["by"] };
}

function parseItem(v: unknown): HandoffItem | undefined {
  if (!closed(v, ["handoff_ref", "action_ref", "created_at", "age", "mode", "would_have", "state", "state_text", "reason", "target", "can_open", "opened"])) return undefined;
  const ref = v["handoff_ref"];
  const actionRef = v["action_ref"];
  const age = v["age"];
  const mode = v["mode"];
  const state = STATES.find((s) => s === v["state"]);
  const reason = v["reason"];
  const target = v["target"];
  const opened = openedOf(v["opened"]);
  if (typeof ref !== "string" || !REF.test(ref) || !(actionRef === null || (typeof actionRef === "string" && INV.test(actionRef))) || !stamp(v["created_at"])) return undefined;
  if (!closed(age, ["seconds", "text"]) || !whole(age["seconds"]) || !label(age["text"], 80)) return undefined;
  if (!(mode === null || (typeof mode === "string" && (MODES as readonly string[]).includes(mode)))) return undefined;
  if (typeof v["would_have"] !== "boolean" || typeof v["can_open"] !== "boolean" || !state || !label(v["state_text"], 80) || opened === undefined) return undefined;
  let reasonText: string | null = null;
  if (reason !== null) {
    if (!closed(reason, ["text"]) || !plain(reason["text"])) return undefined;
    reasonText = reason["text"];
  }
  if (!closed(target, ["confirmed", "reference_masked", "text"]) || typeof target["confirmed"] !== "boolean" || !label(target["text"], 80)) return undefined;
  let targetText: string;
  if (target["confirmed"]) {
    if (!masked(target["reference_masked"])) return undefined;
    targetText = target["reference_masked"];
  } else {
    if (target["reference_masked"] !== null || target["text"] !== NOT_CONFIRMED) return undefined;
    targetText = NOT_CONFIRMED;
  }
  // the rules that tie the state to the rest (the contract's conditionals)
  const shadow = mode === "SHADOW";
  if (v["would_have"] !== shadow || shadow !== (state === "WOULD_HAVE_SHADOW") || (shadow && opened !== null)) return undefined;
  if (v["can_open"] && state !== "WAITING_TO_BE_OPENED") return undefined;
  if (state === "WAITING_TO_BE_OPENED" && (opened !== null || (mode !== "ASSISTED" && mode !== "GOVERNED"))) return undefined;
  if (state === "OPENED" && opened === null) return undefined;
  if (state === "HANDED_OVER" && opened !== null) return undefined;
  if (state === "NOT_HANDED_OFF" && (opened !== null || mode === "SHADOW" || mode === "ASSISTED" || mode === "GOVERNED")) return undefined;
  return {
    ref, actionRef, createdAt: v["created_at"], ageSeconds: age["seconds"], ageText: age["text"], mode, state, stateText: v["state_text"], reason: reasonText,
    target: { confirmed: target["confirmed"], text: targetText }, canOpen: v["can_open"], opened,
  };
}

/** The list of a response, or undefined when the response is not exactly console-handoff-list.v1. */
export function parseHandoffList(v: unknown): HandoffList | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "filter", "waiting", "items", "page"])) return undefined;
  if (v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"])) return undefined;
  const ks = v["kill_switch"];
  if (!closed(ks, ["on", "since", "scoped_brakes"]) || typeof ks["on"] !== "boolean" || !(ks["since"] === null || stamp(ks["since"])) || !whole(ks["scoped_brakes"])) return undefined;
  const filter = v["filter"];
  if ((filter !== "UNOPENED" && filter !== "ALL") || !whole(v["waiting"]) || !Array.isArray(v["items"])) return undefined;
  const page = v["page"];
  if (!closed(page, ["returned", "next_cursor"]) || !whole(page["returned"]) || !(page["next_cursor"] === null || (typeof page["next_cursor"] === "string" && CURSOR.test(page["next_cursor"])))) return undefined;
  if (page["returned"] !== v["items"].length) return undefined;
  const items: HandoffItem[] = [];
  for (const raw of v["items"]) {
    const it = parseItem(raw);
    if (!it) return undefined;
    items.push(it);
  }
  return { asOf: v["as_of"], filter, waiting: v["waiting"], items, nextCursor: page["next_cursor"] };
}

/** The names of the two lists: what each holds, not a judgement. "Waiting to be opened" is only the count of those that really wait. */
export function filterText(f: Filter): string {
  return f === "UNOPENED" ? "Not opened yet" : "All handoffs";
}

/** The words of the number waiting that every page shows: the number the backend counted, or that it is not available. */
export function waitingText(n: number | null): string {
  return n === null ? "Handoffs waiting: not available" : `Handoffs waiting: ${n}`;
}

const MAX_BODY = 262144;

export type Loaded<T> = { status: "ok"; value: T } | { status: "signedOut" } | { status: "failed" };

async function readJson(res: Response): Promise<unknown | undefined> {
  const text = await res.text();
  if (text.length > MAX_BODY) return undefined;
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return undefined;
  }
}

/** One page of the list. The filter and the cursor are the page's only inputs; the page size is the backend's. */
export async function loadHandoffs(f: typeof fetch, filter: Filter, cursor: string | null): Promise<Loaded<HandoffList>> {
  const q = new URLSearchParams({ filter });
  if (cursor) q.set("cursor", cursor);
  try {
    const res = await f(`/console/v1/handoffs?${q.toString()}`, { credentials: "same-origin", cache: "no-store", headers: { "X-Noema-Background": "poll" } });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "failed" };
    const list = parseHandoffList(await readJson(res));
    return list ? { status: "ok", value: list } : { status: "failed" };
  } catch {
    return { status: "failed" };
  }
}
