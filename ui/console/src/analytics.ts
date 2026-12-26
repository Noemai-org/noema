// UI-08 CONSOLE-5 (REQ-UI-003, AGENT-13; A1901 item 2, A1903, A1904): the page's view of console-analytics.v1: volume, resolution, autonomy, speed, why Noema stopped, approvals, reliability, value, SHADOW and version
// changes over a period and the same part of the previous period, with the six filters the backend applied. Read-only; the page counts nothing. The query holds only the six filters, each at most once.
import { getParsed, type Loaded } from "./fetching.js";
import { parseKill, parsePeriod, type KillSwitch, type Period } from "./dashboard.js";
import {
  parseBreakdown, parseComparison, parseMarker, parseMeasure, parseMoneyRow, parseRate, parseSpread, parseTrend, plain, whole,
  type Breakdown, type Comparison, type Marker, type Measure, type MoneyRow, type Rate, type Spread, type Status, type Trend,
} from "./measure.js";
import { closed, label, stamp } from "./session.js";

export type PeriodName = "TODAY" | "LAST_7_DAYS" | "LAST_30_DAYS";
export const PERIODS: readonly PeriodName[] = ["TODAY", "LAST_7_DAYS", "LAST_30_DAYS"];
export const MODES = ["OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED"] as const;
export const CHANNELS = ["text", "voice", "proposal"] as const;

export type Filters = { period: PeriodName; capability: string | null; mode: string | null; channel: string | null; reason: string | null; packVersion: string | null };
export const EMPTY_FILTERS = (period: PeriodName): Filters => ({ period, capability: null, mode: null, channel: null, reason: null, packVersion: null });

export type Available = {
  periods: { value: PeriodName; label: string }[];
  capabilities: { id: string; label: string }[];
  channels: { value: string; label: string }[];
  reasons: { key: string; label: string }[];
  packVersions: string[];
};

export type ValueSection = { id: string; exposureId: string; status: Status; rows: MoneyRow[]; text: string; why: string | null; otherUnits: string | null };
export type VersionsSection = { id: string; status: Status; markers: Marker[]; text: string; why: string | null };

export type Analytics = {
  asOf: string;
  listVersion: string;
  killSwitch: KillSwitch;
  period: Period;
  comparison: { basis: string; from: string; to: string };
  filters: Filters;
  available: Available;
  volume: { requests: Comparison; byCapabilityAndChannel: Breakdown; howEnded: Breakdown; perDay: Trend };
  resolution: { verifiedResolutionRate: Rate; handoffRate: Rate; refusalRate: Rate; unknownRate: Rate; answeredWithoutAction: Measure; escalationDecisions: Measure };
  autonomy: { autonomyRate: Rate; completedWithoutPerson: Comparison; completedWithApproval: Measure; handedOff: Measure; perDay: Trend; byCapability: Breakdown };
  speed: { requestToDecision: Spread; decisionToVerified: Spread; approvalWait: Spread; handoffWaitToOpen: Spread };
  whyStopped: { handoff: Breakdown; refusal: Breakdown; clarification: Breakdown };
  approvals: { approved: Rate; declined: Rate; expired: Rate };
  reliability: { unknownResolution: Breakdown; connectorFailures: Breakdown; staleEvidence: Rate; providerFailover: Measure };
  value: ValueSection;
  shadow: { wouldHave: Measure; agreementWithStaff: Measure };
  versions: VersionsSection;
};

const VERSION = /^[A-Za-z0-9_-]{1,64}$/u;
const CAPABILITY = /^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$/u;
const KEY = /^[a-z0-9]{8,32}$/u;
const status = (v: unknown): Status | undefined => (v === "VALUE" || v === "NO_DATA" || v === "NO_SOURCE" ? v : undefined);

function parseFilters(v: unknown): Filters | undefined {
  if (!closed(v, ["period", "capability", "mode", "channel", "reason", "pack_version"])) return undefined;
  const period = PERIODS.find((p) => p === v["period"]);
  const cap = v["capability"];
  const mode = v["mode"];
  const channel = v["channel"];
  const reason = v["reason"];
  const pack = v["pack_version"];
  if (!period || !(cap === null || (typeof cap === "string" && CAPABILITY.test(cap))) || !(mode === null || MODES.some((m) => m === mode)) || !(channel === null || CHANNELS.some((c) => c === channel))
    || !(reason === null || (typeof reason === "string" && KEY.test(reason))) || !(pack === null || label(pack, 80))) return undefined;
  return { period, capability: cap, mode: mode as string | null, channel: channel as string | null, reason, packVersion: pack };
}

function list<T>(v: unknown, max: number, one: (x: unknown) => T | undefined): T[] | undefined {
  if (!Array.isArray(v) || v.length > max) return undefined;
  const out: T[] = [];
  for (const x of v) {
    const p = one(x);
    if (p === undefined) return undefined;
    out.push(p);
  }
  return out;
}

function parseAvailable(v: unknown): Available | undefined {
  if (!closed(v, ["periods", "capabilities", "channels", "reasons", "pack_versions"])) return undefined;
  const periods = list(v["periods"], 3, (x) => (closed(x, ["value", "label"]) && PERIODS.some((p) => p === x["value"]) && label(x["label"], 80) ? { value: x["value"] as PeriodName, label: x["label"] } : undefined));
  const caps = list(v["capabilities"], 200, (x) => (closed(x, ["capability_id", "label"]) && typeof x["capability_id"] === "string" && CAPABILITY.test(x["capability_id"]) && label(x["label"], 80) ? { id: x["capability_id"], label: x["label"] } : undefined));
  const channels = list(v["channels"], 3, (x) => (closed(x, ["value", "label"]) && CHANNELS.some((c) => c === x["value"]) && label(x["label"], 80) ? { value: x["value"] as string, label: x["label"] } : undefined));
  const reasons = list(v["reasons"], 200, (x) => (closed(x, ["key", "label"]) && typeof x["key"] === "string" && KEY.test(x["key"]) && plain(x["label"]) ? { key: x["key"], label: x["label"] } : undefined));
  const packs = list(v["pack_versions"], 100, (x) => (label(x, 80) ? x : undefined));
  if (!periods || periods.length !== 3 || !caps || !channels || !reasons || !packs) return undefined;
  return { periods, capabilities: caps, channels, reasons, packVersions: packs };
}

function parseValue(v: unknown): ValueSection | undefined {
  if (!closed(v, ["metric_id", "exposure_metric_id", "status", "rows", "text", "why", "other_units"])) return undefined;
  const st = status(v["status"]);
  const rows = list(v["rows"], 30, parseMoneyRow);
  const why = v["why"];
  const other = v["other_units"];
  if (!st || !rows || !label(v["text"], 80) || !(why === null || plain(why)) || !(other === null || plain(other)) || typeof v["metric_id"] !== "string" || typeof v["exposure_metric_id"] !== "string") return undefined;
  if ((st === "VALUE") !== (rows.length > 0) || (st === "NO_DATA" && v["text"] !== "No data") || (st === "NO_SOURCE") !== (why !== null)) return undefined;
  if (new Set(rows.map((r) => r.currency)).size !== rows.length) return undefined; // one row for each currency
  return { id: v["metric_id"], exposureId: v["exposure_metric_id"], status: st, rows, text: v["text"], why, otherUnits: other };
}

function parseVersions(v: unknown): VersionsSection | undefined {
  if (!closed(v, ["metric_id", "status", "markers", "text", "why"])) return undefined;
  const st = status(v["status"]);
  const markers = list(v["markers"], 120, parseMarker);
  const why = v["why"];
  if (!st || !markers || !label(v["text"], 80) || !(why === null || plain(why)) || typeof v["metric_id"] !== "string") return undefined;
  if ((st === "VALUE") !== (markers.length > 0) || (st === "NO_DATA" && v["text"] !== "No data") || (st === "NO_SOURCE") !== (why !== null)) return undefined;
  return { id: v["metric_id"], status: st, markers, text: v["text"], why };
}

type P<T> = (v: unknown) => T | undefined;
function group<T extends Record<string, unknown>>(v: unknown, spec: { [K in keyof T]: [string, P<T[K]>] }): T | undefined {
  const keys = Object.values(spec).map((s) => (s as [string, P<unknown>])[0]);
  if (!closed(v, keys)) return undefined;
  const out: Record<string, unknown> = {};
  for (const [name, entry] of Object.entries(spec)) {
    const [key, parse] = entry as [string, P<unknown>];
    const x = parse(v[key]);
    if (x === undefined) return undefined;
    out[name] = x;
  }
  return out as T;
}

export function parseAnalytics(v: unknown): Analytics | undefined {
  if (!closed(v, ["schema_version", "as_of", "list_version", "kill_switch", "period", "comparison", "filters", "available", "volume", "resolution", "autonomy", "speed", "why_stopped", "approvals", "reliability", "value", "shadow", "versions"])) return undefined;
  if (v["schema_version"] !== "1.0" || !stamp(v["as_of"]) || typeof v["list_version"] !== "string" || !VERSION.test(v["list_version"])) return undefined;
  const cmp = v["comparison"];
  if (!closed(cmp, ["basis", "from", "to"]) || !label(cmp["basis"], 80) || !stamp(cmp["from"]) || !stamp(cmp["to"])) return undefined;
  const kill = parseKill(v["kill_switch"]);
  const period = parsePeriod(v["period"]);
  const filters = parseFilters(v["filters"]);
  const available = parseAvailable(v["available"]);
  const volume = group<Analytics["volume"]>(v["volume"], { requests: ["requests", parseComparison], byCapabilityAndChannel: ["by_capability_and_channel", parseBreakdown], howEnded: ["how_ended", parseBreakdown], perDay: ["per_day", parseTrend] });
  const resolution = group<Analytics["resolution"]>(v["resolution"], { verifiedResolutionRate: ["verified_resolution_rate", parseRate], handoffRate: ["handoff_rate", parseRate], refusalRate: ["refusal_rate", parseRate], unknownRate: ["unknown_rate", parseRate], answeredWithoutAction: ["answered_without_action", parseMeasure], escalationDecisions: ["escalation_decisions", parseMeasure] });
  const autonomy = group<Analytics["autonomy"]>(v["autonomy"], { autonomyRate: ["autonomy_rate", parseRate], completedWithoutPerson: ["completed_without_person", parseComparison], completedWithApproval: ["completed_with_approval", parseMeasure], handedOff: ["handed_off", parseMeasure], perDay: ["per_day", parseTrend], byCapability: ["by_capability", parseBreakdown] });
  const speed = group<Analytics["speed"]>(v["speed"], { requestToDecision: ["request_to_decision", parseSpread], decisionToVerified: ["decision_to_verified", parseSpread], approvalWait: ["approval_wait", parseSpread], handoffWaitToOpen: ["handoff_wait_to_open", parseSpread] });
  const why = group<Analytics["whyStopped"]>(v["why_stopped"], { handoff: ["handoff", parseBreakdown], refusal: ["refusal", parseBreakdown], clarification: ["clarification", parseBreakdown] });
  const approvals = group<Analytics["approvals"]>(v["approvals"], { approved: ["approved", parseRate], declined: ["declined", parseRate], expired: ["expired", parseRate] });
  const reliability = group<Analytics["reliability"]>(v["reliability"], { unknownResolution: ["unknown_resolution", parseBreakdown], connectorFailures: ["connector_failures", parseBreakdown], staleEvidence: ["stale_evidence", parseRate], providerFailover: ["provider_failover", parseMeasure] });
  const value = parseValue(v["value"]);
  const shadow = group<Analytics["shadow"]>(v["shadow"], { wouldHave: ["would_have", parseMeasure], agreementWithStaff: ["agreement_with_staff", parseMeasure] });
  const versions = parseVersions(v["versions"]);
  if (!kill || !period || !filters || !available || !volume || !resolution || !autonomy || !speed || !why || !approvals || !reliability || !value || !shadow || !versions) return undefined;
  return {
    asOf: v["as_of"], listVersion: v["list_version"], killSwitch: kill, period, comparison: { basis: cmp["basis"], from: cmp["from"], to: cmp["to"] }, filters, available,
    volume, resolution, autonomy, speed, whyStopped: why, approvals, reliability, value, shadow, versions,
  };
}

/** The address of the analytics for some filters: exactly the six members of the contract's query, the period always and the others only when set. */
export function analyticsPath(f: Filters, base = "/console/v1/analytics"): string {
  const q = new URLSearchParams({ period: f.period });
  if (f.capability) q.set("capability", f.capability);
  if (f.mode) q.set("mode", f.mode);
  if (f.channel) q.set("channel", f.channel);
  if (f.reason) q.set("reason", f.reason);
  if (f.packVersion) q.set("pack_version", f.packVersion);
  return `${base}?${q.toString()}`;
}
export const exportPath = (f: Filters): string => analyticsPath(f, "/console/v1/analytics/export.csv");

export const loadAnalytics = (f: typeof fetch, filters: Filters, background: boolean): Promise<Loaded<Analytics>> => getParsed(f, analyticsPath(filters), parseAnalytics, background);
export { whole };
