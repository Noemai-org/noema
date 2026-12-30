// UI-08, the control on a held action (REQ-UI-003, REQ-TRU-017; INV-04, INV-07, INV-12, AGENT-13, AGENT-15; WCAG 2.2 AA; the Steward's O9 of docs#485; A2305, A2381): the page's view of console-held-action.v1,
// console-held-start.v1 and console-held-result.v2, and the one body it writes, console-held-decision.v1. The page computes nothing: it draws what the backend returned and sends the operator's own decision to
// START. The decision is taken after a sign-in for that exact decision (A2305): the backend answers where to send the browser, the browser goes there, and when it comes back the shell's one return hook
// confirms it once and shows the backend's words. The page holds no token, no tenant, no person and no permission, and it writes no `allowed` member (the contract has none). Written by hand, held to the
// contracts by their own fixtures.
import { hasDigitRun } from "./digitrun.js";
import { closed, label, stamp } from "./session.js";

export const EXECUTION_STATES = ["NOT_COMMITTED", "NOT_SENT", "SENT_RESULT_UNKNOWN", "VERIFIED_HAPPENED", "VERIFIED_DID_NOT_HAPPEN"] as const;
export type ExecutionState = (typeof EXECUTION_STATES)[number];
export const CONTROL_KINDS = ["OVERRIDE", "REFUSE", "RECHECK", "RECORD_OUTCOME"] as const;
export type ControlKind = (typeof CONTROL_KINDS)[number];
const START_CODES = ["NOT_PERMITTED", "NOT_HELD", "STATE_CHANGED", "HOLD_EXPIRED", "NOT_ALLOWED", "ALREADY_DECIDED", "REASON_REFUSED", "UNAVAILABLE"] as const;
const RESULT_CODES = [...START_CODES, "STEP_UP_REQUIRED", "TOKEN_REPLAYED", "TOKEN_NOT_FOR_REQUEST"] as const;
const HTTP_URL = /^https?:\/\/[^\s]{1,2000}$/u;
const REF = /^inv_[0-9A-Za-z]{2,32}$/u;
const VERSION = /^[A-Za-z0-9_-]{16,128}$/u;
const MAX_BODY = 65536;

export type HeldControl = { kind: ControlKind; enabled: boolean; reason: string | null };
export type HeldAction = {
  asOf: string;
  ref: string;
  version: string;
  state: ExecutionState;
  action: string;
  target: string | null;
  holdReason: string | null;
  advice: string | null;
  evidence: { label: string; value: string }[];
  controls: HeldControl[];
};
export type HeldResult = { result: "RECORDED" | "REFUSED"; code: string | null; text: string };

function plain(v: unknown): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= 200 && !hasDigitRun(v) && !/\p{Cc}/u.test(v);
}
function plainOrNull(v: unknown): string | null | undefined {
  return v === null ? null : plain(v) ? v : undefined;
}

function parseControl(v: unknown): HeldControl | undefined {
  if (!closed(v, ["kind", "enabled", "disabled_reason"])) return undefined;
  const kind = CONTROL_KINDS.find((k) => k === v["kind"]);
  const reason = plainOrNull(v["disabled_reason"]);
  if (!kind || typeof v["enabled"] !== "boolean" || reason === undefined) return undefined;
  if (v["enabled"] !== (reason === null)) return undefined; // enabled carries no reason, disabled carries the backend's
  return { kind, enabled: v["enabled"], reason };
}

/** The hold of a response, or undefined when the response is not exactly console-held-action.v1 (including its two rules: an unknown result lists no override or refusal, and no other hold lists a re-check or a recorded outcome). */
export function parseHeldAction(v: unknown): HeldAction | undefined {
  if (!closed(v, ["schema_version", "as_of", "action_ref", "hold_version", "execution_state", "action_text", "target_masked", "hold_reason", "advice", "evidence", "controls"]) || v["schema_version"] !== "1.0") return undefined;
  const state = EXECUTION_STATES.find((s) => s === v["execution_state"]);
  const target = v["target_masked"];
  const holdReason = plainOrNull(v["hold_reason"]);
  const advice = plainOrNull(v["advice"]);
  if (!state || !stamp(v["as_of"]) || typeof v["action_ref"] !== "string" || !REF.test(v["action_ref"]) || typeof v["hold_version"] !== "string" || !VERSION.test(v["hold_version"]) || !plain(v["action_text"]) || holdReason === undefined || advice === undefined) return undefined;
  if (!(target === null || label(target, 60)) || !Array.isArray(v["evidence"]) || !Array.isArray(v["controls"])) return undefined;
  const evidence: HeldAction["evidence"] = [];
  for (const e of v["evidence"]) {
    if (!closed(e, ["label", "value_masked"]) || !label(e["label"], 80) || !label(e["value_masked"], 60)) return undefined;
    evidence.push({ label: e["label"], value: e["value_masked"] });
  }
  const allowed: readonly ControlKind[] = state === "SENT_RESULT_UNKNOWN" ? ["RECHECK", "RECORD_OUTCOME"] : ["OVERRIDE", "REFUSE"];
  const controls: HeldControl[] = [];
  for (const c of v["controls"]) {
    const p = parseControl(c);
    if (!p || !allowed.includes(p.kind)) return undefined;
    controls.push(p);
  }
  return { asOf: v["as_of"], ref: v["action_ref"], version: v["hold_version"], state, action: v["action_text"], target, holdReason, advice, evidence, controls };
}

/** The answer to a decision after the return, or undefined when it is not exactly console-held-result.v2. */
export function parseHeldResult(v: unknown): HeldResult | undefined {
  if (!closed(v, ["schema_version", "result", "code", "text"]) || v["schema_version"] !== "1.0" || !plain(v["text"])) return undefined;
  const result = v["result"];
  if (result === "RECORDED") return v["code"] === null ? { result, code: null, text: v["text"] } : undefined;
  if (result === "REFUSED") return typeof v["code"] === "string" && (RESULT_CODES as readonly string[]).includes(v["code"]) ? { result, code: v["code"], text: v["text"] } : undefined;
  return undefined;
}

export type HeldStart = { redirect: string | null; fresh: boolean; refused: { code: string; text: string } | null };

/** The answer to the start of a decision, or undefined when it is not exactly console-held-start.v1 (an address to go to and no refusal, or a refusal and no address). */
export function parseHeldStart(v: unknown): HeldStart | undefined {
  if (!closed(v, ["schema_version", "result", "redirect_to", "fresh_login", "refused"]) || v["schema_version"] !== "1.0" || typeof v["fresh_login"] !== "boolean") return undefined;
  const r = v["refused"];
  let refused: HeldStart["refused"] = null;
  if (r !== null) {
    if (!closed(r, ["code", "text"]) || typeof r["code"] !== "string" || !(START_CODES as readonly string[]).includes(r["code"]) || !plain(r["text"])) return undefined;
    refused = { code: r["code"], text: r["text"] };
  }
  if (v["result"] === "REDIRECT") return typeof v["redirect_to"] === "string" && HTTP_URL.test(v["redirect_to"]) && refused === null ? { redirect: v["redirect_to"], fresh: v["fresh_login"], refused } : undefined;
  return v["result"] === "REFUSED" && v["redirect_to"] === null && refused !== null ? { redirect: null, fresh: v["fresh_login"], refused } : undefined;
}

export type Loaded<T> = { status: "ok"; value: T } | { status: "signedOut" } | { status: "gone" } | { status: "failed" };
export type Started = { status: "ok"; value: HeldStart } | { status: "signedOut" } | { status: "gone" } | { status: "unavailable" };

const path = (ref: string): string => `/console/v1/actions/${encodeURIComponent(ref)}/hold`;

/** Reads the hold of one action. A 404 is the one answer for no hold, a role without the control and a console without it: nothing is drawn. */
export async function loadHeld(f: typeof fetch, ref: string): Promise<Loaded<HeldAction>> {
  try {
    const res = await f(path(ref), { credentials: "same-origin", cache: "no-store" });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status === 404) return { status: "gone" };
    if (res.status !== 200) return { status: "failed" };
    const text = await res.text();
    const value = text.length > MAX_BODY ? undefined : parseHeldAction(JSON.parse(text) as unknown);
    return value === undefined || value.ref !== ref ? { status: "failed" } : { status: "ok", value }; // an answer about another action is no answer
  } catch {
    return { status: "failed" };
  }
}

export type DecisionBody = { schema_version: "1.0"; hold_version: string; decision: ControlKind; reason: string | null; observed: "HAPPENED" | "DID_NOT_HAPPEN" | null };

/** UX only: the backend enforces the reason (its bound, its digit rule). An empty one is not sent. */
export function reasonProblem(text: string): string | null {
  return text.trim() === "" ? "Say why, in your own words. A decision needs a reason." : null;
}

/** The one body the page writes: the version of the hold it was shown, the decision and the person's own words. Nothing else is in it. */
export function decisionBody(kind: ControlKind, version: string, reason: string, observed: "HAPPENED" | "DID_NOT_HAPPEN" | null): DecisionBody {
  return { schema_version: "1.0", hold_version: version, decision: kind, reason: kind === "RECHECK" ? null : reason.trim(), observed: kind === "RECORD_OUTCOME" ? observed : null };
}

/** Starts one decision: the backend checks it and answers where to send the browser for the sign-in of that exact decision, or why not. Nothing is decided by this call, so an answer that is not clear may be tried again. */
export async function startHeld(f: typeof fetch, csrf: string, ref: string, body: unknown): Promise<Started> {
  try {
    const res = await f(`${path(ref)}/start`, { method: "POST", credentials: "same-origin", cache: "no-store", headers: { "Content-Type": "application/json", "X-Noema-CSRF": csrf }, body: JSON.stringify(body) });
    if (res.status === 401) return { status: "signedOut" };
    if (res.status === 404) return { status: "gone" };
    if (res.status !== 200) return { status: "unavailable" };
    const text = await res.text();
    const value = text.length > MAX_BODY ? undefined : parseHeldStart(JSON.parse(text) as unknown);
    return value === undefined ? { status: "unavailable" } : { status: "ok", value };
  } catch {
    return { status: "unavailable" };
  }
}

export type Begun = { kind: "going" } | { kind: "refused"; text: string } | { kind: "again" } | { kind: "problem"; text: string } | { kind: "signedOut" } | { kind: "gone" };

/** Begins one decision: a blank reason is not sent (the backend checks the rest); the browser is sent where the backend said, once, and nowhere else; a refusal is shown in the backend's words and goes nowhere. */
export async function beginDecision(f: typeof fetch, csrf: string, ref: string, body: DecisionBody | Record<string, never>, go: (url: string) => void): Promise<Begun> {
  if ("decision" in body && body.decision !== "RECHECK") {
    const p = reasonProblem(body.reason ?? "");
    if (p) return { kind: "problem", text: p };
  }
  const r = await startHeld(f, csrf, ref, body);
  if (r.status === "signedOut" || r.status === "gone") return { kind: r.status };
  if (r.status === "unavailable") return { kind: "again" };
  if (r.value.redirect !== null) {
    go(r.value.redirect);
    return { kind: "going" };
  }
  return { kind: "refused", text: r.value.refused?.text ?? "Nothing was changed." };
}

/** Where the focus goes on a key inside the popup, so that it never leaves it: the index of the control to focus, or null to leave the key alone. `index` is where the focus is now (-1 when outside). */
export function nextFocus(key: string, shift: boolean, index: number, count: number): number | null {
  if (key !== "Tab" || count <= 0) return null;
  if (index < 0) return shift ? count - 1 : 0;
  if (!shift && index === count - 1) return 0;
  if (shift && index === 0) return count - 1;
  return null;
}
