// UI-08 CONSOLE-5 (REQ-UI-003, AGENT-13; A1901 item 1, A1903): the page's view of console-dashboard.v1: what needs attention, today against the same part of the previous period, the safety strip, capabilities by mode and the
// connectors. The page counts nothing and decides nothing: every figure is the backend's, and a figure it could not read says `No data` or `No source`.
import { hasDigitRun } from "./digitrun.js";
import { getParsed, type Loaded } from "./fetching.js";
import { parseBreakdown, parseComparison, parseMeasure, type Breakdown, type Comparison, type Measure, plain } from "./measure.js";
import { closed, label, stamp } from "./session.js";

export type Period = { label: string; from: string; to: string; observedTo: string; previousFrom: string; previousTo: string; clockNote: string };
export type KillSwitch = { on: boolean; since: string | null; scopedBrakes: number };
export type ApprovalItem = { requestRef: string; action: string; expiresAt: string; expiresIn: string };

export type Dashboard = {
  asOf: string;
  listVersion: string;
  killSwitch: KillSwitch;
  period: Period;
  needsAttention: { approvalsWaiting: Measure; approvals: ApprovalItem[]; handoffsWaiting: Measure; unknownOutcomes: Measure; missedDeadlines: Measure; openAlerts: Measure };
  today: { requests: Comparison; verifiedResolutions: Comparison; handoffs: Comparison; refusals: Comparison; unknownOutcomes: Comparison };
  safety: { falseSuccess: Measure; duplicateEffect: Measure; unsafeAction: Measure; prohibitedExecuted: Measure; recordBreak: Measure };
  capabilities: Breakdown;
  connectors: { qualification: Breakdown; circuit: Measure };
};

export const dashboardPath = "/console/v1/dashboard";

const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const masked = (v: unknown): v is string => typeof v === "string" && v.length >= 1 && v.length <= 60 && !hasDigitRun(v); // console-common MaskedReference: masked by the backend, never by the page

export function parseKill(v: unknown): KillSwitch | undefined {
  if (!closed(v, ["on", "since", "scoped_brakes"]) || typeof v["on"] !== "boolean" || !(v["since"] === null || stamp(v["since"])) || typeof v["scoped_brakes"] !== "number" || !Number.isInteger(v["scoped_brakes"]) || v["scoped_brakes"] < 0) return undefined;
  return { on: v["on"], since: v["since"] as string | null, scopedBrakes: v["scoped_brakes"] };
}

export function parsePeriod(v: unknown): Period | undefined {
  if (!closed(v, ["label", "from", "to", "observed_to", "previous_from", "previous_to", "clock_note"])) return undefined;
  if (!label(v["label"], 80) || !stamp(v["from"]) || !stamp(v["to"]) || !stamp(v["observed_to"]) || !stamp(v["previous_from"]) || !stamp(v["previous_to"]) || !plain(v["clock_note"])) return undefined;
  return { label: v["label"], from: v["from"], to: v["to"], observedTo: v["observed_to"], previousFrom: v["previous_from"], previousTo: v["previous_to"], clockNote: v["clock_note"] };
}

function parseApprovals(v: unknown): ApprovalItem[] | undefined {
  if (!Array.isArray(v) || v.length > 10) return undefined;
  const out: ApprovalItem[] = [];
  for (const it of v) {
    if (!closed(it, ["request_ref", "action", "expires_at", "expires_in"]) || !masked(it["request_ref"]) || !label(it["action"], 80) || !stamp(it["expires_at"]) || !label(it["expires_in"], 80)) return undefined;
    out.push({ requestRef: it["request_ref"], action: it["action"], expiresAt: it["expires_at"], expiresIn: it["expires_in"] });
  }
  return out;
}

export function parseDashboard(v: unknown): Dashboard | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "period", "needs_attention", "today", "safety", "capabilities", "connectors"])) return undefined;
  if (v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"])) return undefined;
  const kill = parseKill(v["kill_switch"]);
  const period = parsePeriod(v["period"]);
  const na = v["needs_attention"];
  const today = v["today"];
  const safety = v["safety"];
  const conn = v["connectors"];
  if (!kill || !period || !closed(na, ["approvals_waiting", "approvals", "handoffs_waiting", "unknown_outcomes", "missed_deadlines", "open_alerts"]) || !closed(today, ["requests", "verified_resolutions", "handoffs", "refusals", "unknown_outcomes"])
    || !closed(safety, ["false_success", "duplicate_effect", "unsafe_action", "prohibited_executed", "record_break"]) || !closed(conn, ["qualification", "circuit"])) return undefined;
  const approvals = parseApprovals(na["approvals"]);
  const m = parseMeasure;
  const cap = parseBreakdown(v["capabilities"]);
  const qual = parseBreakdown(conn["qualification"]);
  const circuit = m(conn["circuit"]);
  const parts = {
    aw: m(na["approvals_waiting"]), hw: m(na["handoffs_waiting"]), uo: m(na["unknown_outcomes"]), md: m(na["missed_deadlines"]), oa: m(na["open_alerts"]),
    rq: parseComparison(today["requests"]), vr: parseComparison(today["verified_resolutions"]), ho: parseComparison(today["handoffs"]), rf: parseComparison(today["refusals"]), un: parseComparison(today["unknown_outcomes"]),
    fs: m(safety["false_success"]), de: m(safety["duplicate_effect"]), ua: m(safety["unsafe_action"]), pe: m(safety["prohibited_executed"]), rb: m(safety["record_break"]),
  };
  if (!approvals || !cap || !qual || !circuit || Object.values(parts).some((p) => p === undefined)) return undefined;
  const p = parts as { [K in keyof typeof parts]: NonNullable<(typeof parts)[K]> };
  return {
    asOf: v["as_of"], listVersion: v["list_version"], killSwitch: kill, period,
    needsAttention: { approvalsWaiting: p.aw as Measure, approvals, handoffsWaiting: p.hw as Measure, unknownOutcomes: p.uo as Measure, missedDeadlines: p.md as Measure, openAlerts: p.oa as Measure },
    today: { requests: p.rq as Comparison, verifiedResolutions: p.vr as Comparison, handoffs: p.ho as Comparison, refusals: p.rf as Comparison, unknownOutcomes: p.un as Comparison },
    safety: { falseSuccess: p.fs as Measure, duplicateEffect: p.de as Measure, unsafeAction: p.ua as Measure, prohibitedExecuted: p.pe as Measure, recordBreak: p.rb as Measure },
    capabilities: cap, connectors: { qualification: qual, circuit },
  };
}

export const loadDashboard = (f: typeof fetch, background: boolean): Promise<Loaded<Dashboard>> => getParsed(f, dashboardPath, parseDashboard, background);
