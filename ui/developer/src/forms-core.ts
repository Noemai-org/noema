// DPT-03: what the sandbox forms send and how they read the answer. Pure: no page, no network. The browser script (forms.ts) and the tests both use it.
// Who ran a readiness test is never sent: the server records every request as a rehearsal (design v3.2 section 10).
const BASE = "/sandbox/api/v1";
export const SUITE_IDS = ["schema", "signature_replay", "cross_tenant", "principal_delegation", "prompt_injection", "target_resolution", "concurrency_revocation", "connector_retry_late_send", "unknown_recovery", "record_integrity", "write_boundary"] as const;
export const STATUS_IDS = ["passed", "failed", "blocked", "not_run", "not_applicable"] as const;
export const FORMS = {
  validate: { route: `${BASE}/validate/operation-contract` }, attack: { route: `${BASE}/attacks` }, conformance: { route: `${BASE}/conformance/runs` }, readiness: { route: `${BASE}/readiness/runs` }, attest: { route: `${BASE}/readiness/attestations` }, qualify: { route: `${BASE}/connectors/qualifications` },
  run: { route: `${BASE}/runs` }, reset: { route: `${BASE}/reset` }, fault: { route: `${BASE}/faults` }, sign: { route: `${BASE}/sign` }, receipts: { route: `${BASE}/receipts` }, held: { route: `${BASE}/held/decisions` }, heldlist: { route: `${BASE}/held` },
} as const;
export type FormId = keyof typeof FORMS;

export interface Values { document?: string; deployment_id?: string; scenario_id?: string; fault_id?: string; method?: string; path?: string; body?: string; correlation?: string; held_id?: string; decision?: string; reason?: string; read?: string; ask?: string; act?: string; unknown?: string; statuses?: Record<string, string> }
export type Built = { ok: true; route: string; body: string; method: "GET" | "POST" } | { ok: false; reason: "empty" | "unknown_form" | "bad_status" };

const isStatus = (s: unknown): boolean => typeof s === "string" && (STATUS_IDS as readonly string[]).includes(s);

export function buildRequest(form: string, v: Values): Built {
  if (!Object.hasOwn(FORMS, form)) return { ok: false, reason: "unknown_form" };
  const route = FORMS[form as FormId].route;
  if (form === "validate") {
    const doc = (v.document ?? "").trim();
    return doc === "" ? { ok: false, reason: "empty" } : { ok: true, route, body: doc, method: "POST" };
  }
  if (form === "conformance") {
    const entries = Object.entries(v.statuses ?? {});
    if (entries.length === 0) return { ok: false, reason: "empty" };
    if (!entries.every(([s, st]) => (SUITE_IDS as readonly string[]).includes(s) && isStatus(st))) return { ok: false, reason: "bad_status" };
    return { ok: true, route, body: JSON.stringify({ results: entries.map(([suite, status]) => ({ suite, status })) }), method: "POST" };
  }
  const dep = (v.deployment_id ?? "").trim();
  if (dep === "") return { ok: false, reason: "empty" };
  if (form === "attack") return { ok: true, route, body: JSON.stringify({ deployment_id: dep }), method: "POST" };
  const word = (x: string | undefined): string => (x ?? "").trim();
  if (form === "qualify") {
    const c = word(v.connector_id), k = word(v.command);
    return c === "" || k === "" ? { ok: false, reason: "empty" } : { ok: true, route, body: JSON.stringify({ deployment_id: dep, connector_id: c, command: k }), method: "POST" };
  }
  if (form === "reset" || form === "attest") return { ok: true, route, body: JSON.stringify({ deployment_id: dep }), method: "POST" };
  if (form === "run") return word(v.scenario_id) === "" ? { ok: false, reason: "empty" } : { ok: true, route, body: JSON.stringify({ deployment_id: dep, scenario_id: word(v.scenario_id) }), method: "POST" };
  if (form === "fault") return word(v.fault_id) === "" ? { ok: false, reason: "empty" } : { ok: true, route, body: JSON.stringify({ deployment_id: dep, fault_id: word(v.fault_id) }), method: "POST" };
  if (form === "sign") {
    const method = word(v.method), path = word(v.path);
    if (method !== "GET" && method !== "POST") return { ok: false, reason: "bad_status" };
    if (!/^\/[A-Za-z0-9._~/%-]{0,200}$/.test(path)) return { ok: false, reason: "bad_status" };
    return { ok: true, route, body: JSON.stringify({ deployment_id: dep, method, path, body: v.body ?? "" }), method: "POST" };
  }
  if (form === "heldlist") return { ok: true, route: `${route}?deployment_id=${encodeURIComponent(dep)}`, body: "", method: "GET" };
  if (form === "receipts") return word(v.correlation) === "" ? { ok: false, reason: "empty" } : { ok: true, route: `${route}?deployment_id=${encodeURIComponent(dep)}&correlation=${encodeURIComponent(word(v.correlation))}`, body: "", method: "GET" };
  if (form === "held") {
    const decision = word(v.decision);
    if (word(v.held_id) === "") return { ok: false, reason: "empty" };
    if (decision !== "override" && decision !== "refuse") return { ok: false, reason: "bad_status" };
    return { ok: true, route, body: JSON.stringify({ deployment_id: dep, held_id: word(v.held_id), decision, reason: (v.reason ?? "").trim() }), method: "POST" };
  }
  if (![v.read, v.ask, v.act, v.unknown].every(isStatus)) return { ok: false, reason: "bad_status" };
  return { ok: true, route, body: JSON.stringify({ deployment_id: dep, read: v.read, ask: v.ask, act: v.act, unknown: v.unknown }), method: "POST" };
}

export type State = "ok" | "refused" | "denied" | "unavailable" | "too_large" | "not_found" | "unreadable" | "signed_out";
export interface Detail { words?: string[]; values?: string[]; what?: string; known?: string; next?: string; reference?: string; missing?: string[]; unclassified?: string[]; bad_class?: string[]; held?: number; got_through?: number; unobservable?: number; results?: { attack_id?: string; verdict: string; suite?: string; status?: string }[] }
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
    else if (status === 400 || status === 409 || e.code === "PRODUCTION_REFUSED") state = "refused";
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
  if (form === "qualify") {
    // A tier is read only from a body that says it was measured, is for the sandbox only, and carries its probes (INV-34, AGENT-21).
    const obs = isObj(json.observations) ? Object.keys(json.observations) : [];
    const tier = String(json.tier);
    return json.measured === true && json.sandbox_only === true && ["A", "B", "C"].includes(tier) && obs.length > 0
      ? { state: "ok", headline: "measured", detail: { words: [`tier-${tier.toLowerCase()}`], values: [`${String(json.qualified_at)} ${String(json.valid_until)}`] }, good: tier === "A" } : unreadable();
  }
  if (form === "attest") {
    // Only a body that carries a dated, expiring attestation and four passed parts is an attestation; anything else is never claimed as one.
    const ps = isObj(json.parts) ? json.parts : null;
    const all = ps !== null && ["read", "ask", "act", "unknown"].every((k) => ps[k] === "passed");
    return json.rehearsal === false && all && typeof json.issued_at === "string" && typeof json.expires_at === "string" && typeof json.config_hash === "string"
      ? { state: "ok", headline: "attested", detail: { values: [`${String(json.issued_at)} ${String(json.expires_at)}`] }, good: true } : unreadable();
  }
  const words = (...w: string[]): string[] => w.map((x) => x.toLowerCase().replace(/_/g, "-"));
  if (form === "run") {
    const o = String(json.outcome), st = String(json.exec_state);
    const okPair = (o === "EXECUTE" && (st === "VERIFIED_HAPPENED" || st === "VERIFIED_DID_NOT_HAPPEN")) || (o === "HOLD" && (st === "NOT_COMMITTED" || st === "SENT_RESULT_UNKNOWN")) || ((o === "REFUSE" || o === "HANDOFF") && st === "NOT_COMMITTED");
    const named = ["EXECUTE", "REFUSE", "HOLD", "HANDOFF"].includes(o) && ["NOT_COMMITTED", "COMMITTED_NOT_SENT", "SENT_RESULT_UNKNOWN", "VERIFIED_HAPPENED", "VERIFIED_DID_NOT_HAPPEN"].includes(st);
    if (!named || (json.status !== "passed" && json.status !== "failed") || (json.status === "passed" && !okPair)) return unreadable();
    const passed = json.status === "passed";
    return { state: "ok", headline: passed ? "run-passed" : "run-failed", good: passed, detail: { words: words(o, st), values: typeof json.correlation === "string" ? [json.correlation] : [] } };
  }
  if (form === "reset") return json.reset === true ? { state: "ok", headline: "reset-done", detail: {}, good: true } : unreadable();
  if (form === "fault") return json.applied === true ? { state: "ok", headline: "applied", detail: {}, good: true } : unreadable();
  if (form === "sign") return typeof json.header_name === "string" && typeof json.header_value === "string" && json.header_value !== "" ? { state: "ok", headline: "signed", detail: { values: [`${json.header_name}: ${json.header_value}`] }, good: true } : unreadable();
  if (form === "receipts") {
    if (!Array.isArray(json.receipts)) return unreadable();
    const rs = json.receipts.filter(isObj);
    if (rs.length !== json.receipts.length) return unreadable();
    return { state: "ok", headline: rs.length > 0 ? "found" : "none", good: false, detail: { values: rs.map((r) => `${String(r.id)} ${String(r.kind)} ${String(r.state).toLowerCase().replace(/_/g, " ")}`) } };
  }
  if (form === "heldlist") {
    if (!Array.isArray(json.held)) return unreadable();
    const hs = json.held.filter(isObj);
    return { state: "ok", headline: hs.length > 0 ? "listed" : "no-held", good: false, detail: { values: hs.map((h) => `${String(h.id)} ${String(h.scenario_id)}`) } };
  }
  if (form === "held") return json.recorded === true && (json.decision === "override" || json.decision === "refuse") ? { state: "ok", headline: "decided", detail: { words: [String(json.decision)] }, good: true } : unreadable();
  return unreadable();
}
