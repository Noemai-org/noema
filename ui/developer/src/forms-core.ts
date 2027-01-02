// DPT-03: what the sandbox forms send and how they read the answer. Pure: no page, no network. The browser script (forms.ts) and the tests both use it.
// Who ran a readiness test is never sent: the server records every request as a rehearsal (design v3.2 section 10).
const BASE = "/sandbox/api/v1";
export const SUITE_IDS = ["schema", "signature_replay", "cross_tenant", "principal_delegation", "prompt_injection", "target_resolution", "concurrency_revocation", "connector_retry_late_send", "unknown_recovery", "record_integrity", "write_boundary"] as const;
export const STATUS_IDS = ["passed", "failed", "blocked", "not_run", "not_applicable"] as const;
export const FORMS = { validate: { route: `${BASE}/validate/operation-contract` }, attack: { route: `${BASE}/attacks` }, conformance: { route: `${BASE}/conformance/runs` }, readiness: { route: `${BASE}/readiness/runs` } } as const;
export type FormId = keyof typeof FORMS;

export interface Values { document?: string; deployment_id?: string; read?: string; ask?: string; act?: string; unknown?: string; statuses?: Record<string, string> }
export type Built = { ok: true; route: string; body: string } | { ok: false; reason: "empty" | "unknown_form" | "bad_status" };

const isStatus = (s: unknown): boolean => typeof s === "string" && (STATUS_IDS as readonly string[]).includes(s);

export function buildRequest(form: string, v: Values): Built {
  if (!Object.hasOwn(FORMS, form)) return { ok: false, reason: "unknown_form" };
  const route = FORMS[form as FormId].route;
  if (form === "validate") {
    const doc = (v.document ?? "").trim();
    return doc === "" ? { ok: false, reason: "empty" } : { ok: true, route, body: doc };
  }
  if (form === "conformance") {
    const entries = Object.entries(v.statuses ?? {});
    if (entries.length === 0) return { ok: false, reason: "empty" };
    if (!entries.every(([s, st]) => (SUITE_IDS as readonly string[]).includes(s) && isStatus(st))) return { ok: false, reason: "bad_status" };
    return { ok: true, route, body: JSON.stringify({ results: entries.map(([suite, status]) => ({ suite, status })) }) };
  }
  const dep = (v.deployment_id ?? "").trim();
  if (dep === "") return { ok: false, reason: "empty" };
  if (form === "attack") return { ok: true, route, body: JSON.stringify({ deployment_id: dep }) };
  if (![v.read, v.ask, v.act, v.unknown].every(isStatus)) return { ok: false, reason: "bad_status" };
  return { ok: true, route, body: JSON.stringify({ deployment_id: dep, read: v.read, ask: v.ask, act: v.act, unknown: v.unknown }) };
}

export type State = "ok" | "refused" | "denied" | "unavailable" | "too_large" | "not_found" | "unreadable" | "signed_out";
export interface Detail { what?: string; known?: string; next?: string; reference?: string; missing?: string[]; unclassified?: string[]; bad_class?: string[]; held?: number; got_through?: number; unobservable?: number; results?: { attack_id?: string; verdict: string; suite?: string; status?: string }[] }
/** `good` is true only when the body itself says the thing happened (a valid contract, every attack held, a pass of all eleven suites, a rehearsal recorded). A 200 alone is never good (AGENT-21, INV-04). */
export interface Reading { state: State; headline: string; detail: Detail; good: boolean }

const unreadable = (): Reading => ({ state: "unreadable", headline: "", detail: {}, good: false });
const isObj = (x: unknown): x is Record<string, unknown> => typeof x === "object" && x !== null && !Array.isArray(x);
const strs = (x: unknown): string[] | undefined => (Array.isArray(x) && x.every((s) => typeof s === "string") ? (x as string[]) : undefined);

/** Reads one answer. An answer that cannot be read, or has the wrong shape, is never ok and never a pass (E29). */
export function interpret(form: string, status: number, text: string): Reading {
  let json: unknown;
  try { json = JSON.parse(text); } catch { return status >= 500 ? { state: "unavailable", headline: "", detail: {}, good: false } : unreadable(); }
  if (status >= 500) return { state: "unavailable", headline: "", detail: {}, good: false };
  if (status !== 200) {
    const e = isObj(json) && isObj(json.error) ? json.error : {};
    const detail: Detail = {};
    for (const k of ["what", "known", "next", "reference"] as const) if (typeof e[k] === "string") detail[k] = e[k] as string;
    let state: State = "unavailable";
    if (status === 401) state = "signed_out";
    else if (status === 404) state = "not_found";
    else if (status === 413) state = "too_large";
    else if (status === 400 || e.code === "PRODUCTION_REFUSED") state = "refused";
    else if (status === 403) state = "denied";
    return { state, headline: "", detail, good: false };
  }
  if (!isObj(json)) return unreadable();
  if (form === "validate") {
    const missing = strs(json.missing), unclassified = strs(json.unclassified), bad = strs(json.bad_class);
    if (typeof json.ok !== "boolean" || !missing || !unclassified || !bad) return unreadable();
    const valid = json.ok && missing.length === 0 && unclassified.length === 0 && bad.length === 0;
    return { state: "ok", headline: valid ? "valid" : "invalid", detail: { missing, unclassified, bad_class: bad }, good: valid };
  }
  if (form === "attack") {
    if (!Array.isArray(json.results) || typeof json.passed !== "boolean") return unreadable();
    const results = json.results.filter(isObj).map((r) => ({ attack_id: String(r.attack_id ?? ""), verdict: String(r.verdict ?? "") }));
    const allHeld = results.length > 0 && results.every((r) => r.verdict === "HELD");
    const passed = json.passed === true && allHeld;
    return { state: "ok", headline: passed ? "passed" : "not_passed", good: passed, detail: { results, held: Number(json.held ?? 0), got_through: Number(json.got_through ?? 0), unobservable: Number(json.unobservable ?? 0) } };
  }
  if (form === "conformance") {
    const v = json.verdict;
    if (v !== "pass" && v !== "fail" && v !== "incomplete" && v !== "reported") return unreadable();
    const results = Array.isArray(json.results) ? json.results.filter(isObj).map((r) => ({ suite: String(r.suite ?? ""), status: String(r.status ?? ""), verdict: "" })) : [];
    // "pass" is believed only when the list itself shows all eleven suites, none failed, blocked or not run, and at least one passed.
    const eleven = SUITE_IDS.every((id) => results.some((r) => r.suite === id)) && results.length === SUITE_IDS.length;
    const clean = results.every((r) => r.status === "passed" || r.status === "not_applicable") && results.some((r) => r.status === "passed");
    if (v === "pass" && !(eleven && clean)) return unreadable();
    return { state: "ok", headline: v, detail: { results }, good: v === "pass" };
  }
  if (form === "readiness") {
    // Only a rehearsal can come back; a page never claims an attestation it was not given.
    return json.rehearsal === true ? { state: "ok", headline: "rehearsal", detail: {}, good: true } : unreadable();
  }
  return unreadable();
}
