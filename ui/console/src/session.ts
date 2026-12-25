// UI-08 slice 1 (REQ-UI-003, AGENT-13, AGENT-15; design note 2 and 12): the page's view of console-session.v1. The page shows only what the backend verified, in the backend's words, and decides
// nothing: this file checks that a response is exactly the contract before anything is drawn, and gives the words the page itself owns (labels of screens and roles, the honest empty state).
//
// DEBT: these checks are written by hand because tools/codegen/ts.json has no `console` audience yet (the design note, section 13, adds it with the generator's entry-point code; status/UI-08.md).
// The checks are the contract's own: closed object, every member required, the enumerations of console-common.v1, the digit-run rule of its labels.

export const SCREEN_ORDER = ["dashboard", "analytics", "capabilities", "approvals", "handoffs", "cases", "health"] as const;
export type Screen = (typeof SCREEN_ORDER)[number];
const ROLES = ["ops", "approver", "audit"] as const;
export type Role = (typeof ROLES)[number];
const ACTIONS = ["mode.change", "brake.engage", "brake.clear", "handoff.open", "approval.answer"] as const;

export type Session = {
  tenant: { name: string; synthetic: boolean };
  role: Role;
  screens: Screen[];
  actions: string[];
  asOf: string;
  killSwitch: { on: boolean; since: string | null; scopedBrakes: number };
  refreshSeconds: number;
  heartbeatSeconds: number;
  expiresAt: string;
};

const STAMP = /^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$/u;
// The shared digit-run rule (ui/src/privacy.ts, the Record guard's `separators`, contracts/fixtures/digit_run_vectors.json): five digits of any script joined by any number of separators, so a grouped
// card number is a run. Copied here because the console is built from its own source root; test/console-session.test.mjs holds it to the shared vectors.
const SEPARATORS = String.raw`\t\n\f\r \x0b\x1c-\x1f\x85\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\u2212\u00b7\u30fb\uff0e\uff0f\uff1a\uff3f`;
const DIGIT_RUN = new RegExp(String.raw`\p{Nd}(?:[${SEPARATORS}]*\p{Nd}){4}`, "u");
const MAX_SAFE = 9007199254740991;

function isObject(v: unknown): v is Record<string, unknown> {
  return typeof v === "object" && v !== null && !Array.isArray(v);
}
function closed(v: unknown, keys: readonly string[]): v is Record<string, unknown> {
  if (!isObject(v)) return false;
  const have = Object.keys(v);
  return have.length === keys.length && keys.every((k) => k in v);
}
function label(v: unknown, max: number): v is string {
  return typeof v === "string" && v.length >= 1 && v.length <= max && !DIGIT_RUN.test(v);
}
function stamp(v: unknown): v is string {
  return typeof v === "string" && STAMP.test(v);
}
function positive(v: unknown): v is number {
  return typeof v === "number" && Number.isInteger(v) && v >= 1 && v <= MAX_SAFE;
}
function set<T extends string>(v: unknown, allowed: readonly T[], min: number): T[] | undefined {
  if (!Array.isArray(v) || v.length < min || v.length > allowed.length) return undefined;
  const out: T[] = [];
  for (const x of v) {
    if (typeof x !== "string" || !(allowed as readonly string[]).includes(x) || out.includes(x as T)) return undefined;
    out.push(x as T);
  }
  return out;
}

/** The session of a response, or undefined when the response is not exactly console-session.v1. */
export function parseSession(v: unknown): Session | undefined {
  if (!closed(v, ["schema_version", "tenant", "signed_in_as", "role", "screens", "actions", "as_of", "kill_switch", "live", "session_expires_at"])) return undefined;
  if (v["schema_version"] !== "1.0") return undefined;
  const tenant = v["tenant"];
  if (!closed(tenant, ["name", "synthetic"]) || !label(tenant["name"], 80) || typeof tenant["synthetic"] !== "boolean") return undefined;
  if (!label(v["signed_in_as"], 60)) return undefined;
  const role = ROLES.find((r) => r === v["role"]);
  const screens = set(v["screens"], SCREEN_ORDER, 1);
  const actions = set(v["actions"], ACTIONS, 0);
  const ks = v["kill_switch"];
  const live = v["live"];
  if (!role || !screens || !actions || !stamp(v["as_of"]) || !stamp(v["session_expires_at"])) return undefined;
  if (!closed(ks, ["on", "since", "scoped_brakes"]) || typeof ks["on"] !== "boolean" || !(ks["since"] === null || stamp(ks["since"]))) return undefined;
  const brakes = ks["scoped_brakes"];
  if (typeof brakes !== "number" || !Number.isInteger(brakes) || brakes < 0 || brakes > MAX_SAFE) return undefined;
  if (!closed(live, ["heartbeat_interval_seconds", "refresh_interval_seconds"]) || !positive(live["heartbeat_interval_seconds"]) || !positive(live["refresh_interval_seconds"])) return undefined;
  return {
    tenant: { name: tenant["name"], synthetic: tenant["synthetic"] },
    role,
    screens: SCREEN_ORDER.filter((s) => screens.includes(s)),
    actions,
    asOf: v["as_of"],
    killSwitch: { on: ks["on"], since: ks["since"] as string | null, scopedBrakes: brakes },
    refreshSeconds: live["refresh_interval_seconds"],
    heartbeatSeconds: live["heartbeat_interval_seconds"],
    expiresAt: v["session_expires_at"],
  };
}

const SCREEN_LABELS: Record<Screen, string> = {
  dashboard: "Dashboard", analytics: "Analytics", capabilities: "Capabilities", approvals: "Approvals", handoffs: "Handoffs", cases: "Cases", health: "Health",
};
const ROLE_LABELS: Record<Role, string> = { ops: "Operations", approver: "Approver", audit: "Audit" };

export function screenLabel(s: Screen): string {
  return SCREEN_LABELS[s];
}
export function roleLabel(r: Role): string {
  return ROLE_LABELS[r];
}

const WILL_SHOW: Record<Screen, string> = {
  dashboard: "what needs attention, today against the previous period, and the safety strip",
  analytics: "volume, how requests ended, speed, why Noema stopped, and the value of verified corrections",
  capabilities: "each capability's mode, what limits it, and the history of changes",
  approvals: "the actions waiting for an answer, with what is known and what is not",
  handoffs: "the matters Noema handed to a person, and whether they were opened",
  cases: "each case from the request to the proof",
  health: "connectors, providers, delivery channels, Record verification and keys",
};

/** The honest empty state of a screen that is not built yet: it says so, and shows no figure. */
export function emptyState(s: Screen): { title: string; body: string } {
  return { title: "Nothing to show yet", body: `This screen is not available in this release. It will show ${WILL_SHOW[s]}.` };
}

/** The time of an ISO instant as the page shows it: UTC, to the second. */
export function clockTime(iso: string): string {
  return `${iso.slice(11, 19)} UTC`;
}
