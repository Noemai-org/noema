// UI-08 (R20, R27 and R31 of 2 Jan 2027; REQ-UI-003, REQ-SEC-004; INV-12; AGENT-13, AGENT-15): the page's view of console-hold-list.v1, the operator's one list of open holds. The parser checks that a response is
// exactly its contract, rules included, before anything is drawn: a page that is not the contract is no answer. The page holds no tenant, person or key; the cursor it sends is the one the backend gave, sealed
// and bound to this person and page size (the page cannot make or change one). A 404 is no panel: a role without the list, and a console with no list, are one answer.
//
// DEBT: written by hand because tools/codegen/ts.json has no `console` audience yet (see session.ts). The contract's own fixtures hold this parser to it (test/console-hold-list.test.mjs).
import { hasDigitRun } from "./digitrun.js";
import { closed, stamp } from "./session.js";
import { getParsed, type Loaded } from "./fetching.js";

export const HOLD_STATES = ["NOT_COMMITTED", "NOT_SENT", "SENT_RESULT_UNKNOWN"] as const;
export type HoldState = (typeof HOLD_STATES)[number];
const HOLD = /^hld_[0-9A-Za-z]{2,32}$/u;
const ACTION = /^inv_[0-9A-Za-z]{2,32}$/u;
const CURSOR = /^[A-Za-z0-9_.-]{1,512}$/u;

export type HoldSummary = { ref: string; actionRef: string; state: HoldState; action: string; reason: string; createdAt: string; notAfter: string };
export type HoldList = { holds: HoldSummary[]; nextCursor: string | null };

function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v) && !/\p{Cc}/u.test(v);
}

function summary(v: unknown): HoldSummary | undefined {
  if (!closed(v, ["hold_ref", "action_ref", "state", "action_text", "hold_reason", "created_at", "not_after"])) return undefined;
  const ref = v["hold_ref"], action = v["action_ref"], state = v["state"];
  if (typeof ref !== "string" || !HOLD.test(ref) || typeof action !== "string" || !ACTION.test(action)) return undefined;
  if (!(HOLD_STATES as readonly unknown[]).includes(state)) return undefined;
  if (!plain(v["action_text"]) || !plain(v["hold_reason"]) || !stamp(v["created_at"]) || !stamp(v["not_after"])) return undefined;
  return { ref, actionRef: action, state: state as HoldState, action: v["action_text"], reason: v["hold_reason"], createdAt: v["created_at"], notAfter: v["not_after"] };
}

export function parseHoldList(v: unknown): HoldList | undefined {
  if (!closed(v, ["schema_version", "holds", "next_cursor"]) || v["schema_version"] !== "1.0" || !Array.isArray(v["holds"])) return undefined;
  const holds: HoldSummary[] = [];
  for (const item of v["holds"]) {
    const s = summary(item);
    if (!s) return undefined;
    holds.push(s);
  }
  const next = v["next_cursor"];
  if (next !== null && !(typeof next === "string" && CURSOR.test(next))) return undefined;
  return { holds, nextCursor: next };
}

/** Reads one page. The cursor, when given, is the backend's own; one that is not the contract's shape is never sent. */
export function loadHoldList(f: typeof fetch, cursor: string | null, background = false): Promise<Loaded<HoldList>> {
  if (cursor !== null && !CURSOR.test(cursor)) return Promise.resolve({ status: "failed" });
  const path = cursor === null ? "/console/v1/holds" : `/console/v1/holds?cursor=${cursor}`;
  return getParsed(f, path, parseHoldList, background);
}
