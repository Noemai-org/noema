// UI-08 slice 3 (REQ-UI-003, AGENT-13, AGENT-15; A1891, A1905, A2021, A2043 to A2050): the page's view of console-handoff-list.v1 and of the three answers of an action (console-action-begin, -result). The
// page shows only what the backend verified, in the backend's words, and decides nothing: each parser checks that a response is exactly its contract, rules included, before anything is drawn. A handoff is
// Waiting to be opened or Opened with its age and its reason; a target that is not confirmed says so and holds no reference; there is no member for a channel, a queue, an assignee or a priority.
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (see session.ts). The contracts' own fixtures hold these parsers to the contracts (test/console-handoffs.test.mjs).
import { closed, label, stamp } from "./session.js";

const MAX_SAFE = 9007199254740991;
const DIGIT_RUN = /[0-9]{5}/u;
const MODES = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"] as const;
const STATES = ["WAITING_TO_BE_OPENED", "OPENED", "HANDED_OVER", "WOULD_HAVE_SHADOW", "NOT_HANDED_OFF"] as const;
const REFUSALS = ["NOT_PERMITTED", "SIGN_IN_USED", "SIGN_IN_ENDED", "SIGN_IN_NOT_FOR_THIS", "IN_SHADOW", "NOT_OPENABLE", "NOT_AVAILABLE", "TRY_AGAIN"] as const;
const NOT_CONFIRMED = "not confirmed";

export type HandoffState = (typeof STATES)[number];
export type Filter = "UNOPENED" | "ALL";
export type RefusalCode = (typeof REFUSALS)[number];

export type HandoffItem = {
  ref: string;
  caseRef: string | null;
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
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !DIGIT_RUN.test(v);
}
function masked(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 60 && !DIGIT_RUN.test(v);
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
  if (!closed(v, ["handoff_ref", "case_ref", "created_at", "age", "mode", "would_have", "state", "state_text", "reason", "target", "can_open", "opened"])) return undefined;
  const ref = v["handoff_ref"];
  const caseRef = v["case_ref"];
  const age = v["age"];
  const mode = v["mode"];
  const state = STATES.find((s) => s === v["state"]);
  const reason = v["reason"];
  const target = v["target"];
  const opened = openedOf(v["opened"]);
  if (typeof ref !== "string" || !REF.test(ref) || !(caseRef === null || (typeof caseRef === "string" && INV.test(caseRef))) || !stamp(v["created_at"])) return undefined;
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
    ref, caseRef, createdAt: v["created_at"], ageSeconds: age["seconds"], ageText: age["text"], mode, state, stateText: v["state_text"], reason: reasonText,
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

/** The identity provider's address of an action's silent request, or undefined when the response is not console-action-begin.v1. */
export function parseActionBegin(v: unknown): string | undefined {
  if (!closed(v, ["schema_version", "authorize_url"]) || v["schema_version"] !== "1.0") return undefined;
  const u = v["authorize_url"];
  return typeof u === "string" && /^https:\/\/\S{1,4000}$/u.test(u) ? u : undefined;
}

export type ActionResult = {
  result: "OPENED" | "ALREADY_OPENED" | "REFUSED";
  handoffRef: string;
  opened: { at: string; by: string } | null;
  refusalCode: RefusalCode | null;
  refusalText: string | null;
};

/** The result of an action, or undefined when the response is not exactly console-action-result.v1. */
export function parseActionResult(v: unknown): ActionResult | undefined {
  if (!closed(v, ["schema_version", "kind", "handoff_ref", "result", "opened", "refusal"])) return undefined;
  const result = v["result"];
  const ref = v["handoff_ref"];
  if (v["schema_version"] !== "1.0" || v["kind"] !== "handoff.open" || typeof ref !== "string" || !REF.test(ref)) return undefined;
  if (result !== "OPENED" && result !== "ALREADY_OPENED" && result !== "REFUSED") return undefined;
  const opened = openedOf(v["opened"]);
  if (opened === undefined) return undefined;
  const refusal = v["refusal"];
  let code: RefusalCode | null = null;
  let text: string | null = null;
  if (refusal !== null) {
    if (!closed(refusal, ["code", "text"]) || !plain(refusal["text"])) return undefined;
    const c = REFUSALS.find((r) => r === refusal["code"]);
    if (!c) return undefined;
    code = c;
    text = refusal["text"];
  }
  if (result === "REFUSED" ? opened !== null || refusal === null : opened === null || refusal !== null) return undefined;
  return { result, handoffRef: ref, opened, refusalCode: code, refusalText: text };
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

async function post(f: typeof fetch, path: string, csrf: string, body: unknown): Promise<Response> {
  return f(path, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body: JSON.stringify(body) });
}

/** Asks the console to start opening one handoff: it answers with where the browser goes so that the person's provider issues a token for that one action. */
export async function startOpen(f: typeof fetch, csrf: string, ref: string): Promise<Loaded<string>> {
  try {
    const res = await post(f, "/console/v1/actions", csrf, { schema_version: "1.0", kind: "handoff.open", handoff_ref: ref });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "failed" };
    const url = parseActionBegin(await readJson(res));
    return url ? { status: "ok", value: url } : { status: "failed" };
  } catch {
    return { status: "failed" };
  }
}

/** Gives the console what the provider returned, so that it completes the action. An empty code says the provider returned an error. */
export async function completeOpen(f: typeof fetch, csrf: string, state: string, code: string): Promise<Loaded<ActionResult>> {
  try {
    const res = await post(f, "/console/v1/actions/complete", csrf, { schema_version: "1.0", state, code });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status !== 200) return { status: "failed" };
    const out = parseActionResult(await readJson(res));
    return out ? { status: "ok", value: out } : { status: "failed" };
  } catch {
    return { status: "failed" };
  }
}
