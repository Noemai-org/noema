// The screen registry (design v3.2 section 11A, E47). One entry per screen: route, name, permission, parts used, copy keys, states.
// Adding a screen is one entry here and one component; navigation, titles and the sitemap are driven from this list.

export type StateName = "normal" | "loading" | "empty" | "partly_unavailable" | "stale" | "denied" | "refused" | "held" | "long_running";
export const ALL_STATES: readonly StateName[] = ["normal", "loading", "empty", "partly_unavailable", "stale", "denied", "refused", "held", "long_running"];
export const DOC_STATES: readonly StateName[] = ["normal", "loading", "partly_unavailable", "stale", "denied"];

export type Group = "overview" | "build" | "reference" | "test" | "sandbox";
export type Kind = "doc" | "concept" | "schemas" | "errors" | "sandbox" | "notfound";
export type Permission = "public" | "account";

export interface Screen {
  readonly id: string;
  readonly path: string;
  readonly group: Group;
  readonly kind: Kind;
  readonly permission: Permission;
  readonly parts: readonly string[];
  readonly states: readonly StateName[];
  /** Section keys, in order. Each is `screen.<id>.<section>.h` plus `.p` in the copy file. */
  readonly sections: readonly string[];
  /** Named blocks the page draws from data (code, tables, schemas); a name that is not in `blocks.ts` fails E47. */
  readonly blocks?: readonly string[];
  /** Where each non-normal state's one button goes. */
  readonly stateActions?: Partial<Record<StateName, string>>;
  readonly nav?: boolean;
}

export function copyKeys(s: Screen): string[] {
  const k = [`screen.${s.id}.name`, `screen.${s.id}.title`, `screen.${s.id}.lead`];
  for (const sec of s.sections) k.push(`screen.${s.id}.${sec}.h`, `screen.${s.id}.${sec}.p`);
  return k;
}

const C = ["definition", "why", "lifecycle", "example", "failure", "schema", "security"] as const;
const concept = (slug: string): Screen => ({ id: `concept-${slug}`, path: `/docs/concepts/${slug}`, group: "build", kind: "concept", permission: "public", parts: ["Frame", "Brand", "Panel", "CodeBlock"], states: DOC_STATES, sections: C });

export const CONCEPT_SLUGS = [
  "what-decurrent-does", "proposal-vs-permission", "deployment-identity", "acting-principal", "delegation", "operation-contracts-explained",
  "finding-the-target", "trust-decisions", "confirmation", "grants-and-commitment", "dispatch-and-read-back", "unknown-outcomes",
  "record-and-receipts", "write-boundary", "modes-and-stop",
] as const;

const doc = (id: string, path: string, group: Group, sections: readonly string[], blocks: readonly string[] = [], extra: Partial<Screen> = {}): Screen =>
  ({ id, path, group, kind: "doc", permission: "public", parts: ["Frame", "Brand", "Panel", "Table", "CodeBlock"], states: DOC_STATES, sections, blocks, ...extra });

const sbx = (id: string, path: string, sections: readonly string[], blocks: readonly string[] = [], extra: Partial<Screen> = {}): Screen =>
  ({ id, path, group: "sandbox", kind: "sandbox", permission: "account", parts: ["Frame", "Brand", "Panel", "Table", "CodeBlock", "Chip", "Button"], states: ALL_STATES, sections, blocks, ...extra });

export const REGISTRY: readonly Screen[] = [
  doc("landing", "/developers", "overview", ["model", "profiles", "contracts", "auth", "connectors", "sandbox", "readiness"]),
  doc("quickstart", "/docs/quickstart", "build", ["s1", "s2", "s3", "s4", "s5", "s6", "s7", "s8", "s9", "s10", "s11", "sdks"], ["quickstart-steps"]),
  ...CONCEPT_SLUGS.map(concept),
  doc("authentication", "/docs/authentication", "reference", ["identity", "signature", "replay", "keys", "claims", "errors"], ["auth-profile"]),
  doc("proposals-api", "/docs/proposals-api", "reference", ["verbs", "discover", "resolve", "check", "propose", "follow"], ["verbs-table"]),
  doc("api-reference", "/docs/api-reference", "reference", ["groups", "idempotency", "limits"], ["endpoints"]),
  doc("operation-contracts", "/docs/operation-contracts", "reference", ["sections", "validator", "text", "pack"], ["ten-sections", "form-validate", "schemas-browser"], { kind: "schemas" }),
  doc("connectors", "/docs/connectors", "build", ["role", "credentials", "grant-check", "retries", "declaring", "readback"], ["connector-rules"]),
  doc("mcp", "/docs/mcp", "reference", ["transport", "tools", "versions"]),
  doc("a2a", "/docs/a2a", "reference", ["messages", "provenance"]),
  doc("errors", "/docs/errors", "reference", ["format", "classes", "unknown"], ["error-classes"], { kind: "errors" }),
  doc("changelog", "/docs/changelog", "reference", ["entries"], ["changelog-entries"]),
  doc("status", "/docs/status", "reference", ["now"]),
  doc("support", "/docs/support", "reference", ["route"]),
  doc("test-harness", "/docs/test-harness", "test", ["kinds", "statuses", "suites"], ["conformance-suites"]),
  doc("readiness", "/docs/readiness", "test", ["what", "counts", "expiry"]),
  doc("release", "/docs/release", "build", ["route"]),
  doc("sdks", "/docs/sdks", "build", ["current"]),
  doc("signin-readiness", "/docs/signin-readiness", "reference", ["what", "state"]),
  doc("capability-matrix", "/docs/capability-matrix", "build", ["what", "state"]),
  doc("vocabulary-linter", "/docs/vocabulary-linter", "build", ["what", "state"]),
  doc("pack-replay", "/docs/pack-replay", "build", ["what", "state"]),
  doc("grant-verification", "/docs/grant-verification", "build", ["what", "state"]),
  doc("inspector", "/docs/inspector", "test", ["what", "state"]),
  sbx("sandbox-home", "/sandbox", ["enterprises", "agents", "next"], ["enterprises"], { stateActions: { empty: "/sandbox/run", denied: "/docs/support", partly_unavailable: "/docs/status", held: "/sandbox/requests", long_running: "/sandbox/requests", refused: "/docs/errors", stale: "/sandbox", loading: "/sandbox" } }),
  sbx("sandbox-run", "/sandbox/run", ["editor", "signature", "trust", "confirmation", "dispatch", "readback", "record"], ["nine-stages", "form-sign"]),
  sbx("sandbox-scenarios", "/sandbox/scenarios", ["starters", "results"], ["starter-scenarios", "form-run"]),
  sbx("sandbox-faults", "/sandbox/faults", ["plans", "reset"], ["fault-plans", "form-fault", "form-reset"]),
  sbx("sandbox-break", "/sandbox/break-it", ["runner", "results"], ["form-attack", "attack-results"]),
  sbx("sandbox-conformance", "/sandbox/conformance", ["results", "readiness"], ["form-conformance", "form-readiness", "form-attest", "form-qualify", "conformance-statuses"]),
  sbx("sandbox-requests", "/sandbox/requests", ["list"], ["form-heldlist", "form-held"]),
  sbx("sandbox-request", "/sandbox/requests/:requestId", ["detail", "receipt"], ["nine-stages", "form-receipts"], { nav: false }),
  sbx("sandbox-keys", "/sandbox/keys", ["credentials"]),
  { id: "not-found", path: "/not-found", group: "overview", kind: "notfound", permission: "public", parts: ["Frame", "Brand"], states: ["normal"], sections: [], nav: false },
];

export const GROUP_ORDER: readonly Group[] = ["overview", "build", "reference", "test", "sandbox"];
export function byId(id: string): Screen {
  const s = REGISTRY.find((x) => x.id === id);
  if (!s) throw new Error(`no screen ${id}`);
  return s;
}
/** Links use the registry, never a typed address. */
export function url(id: string, params: Record<string, string> = {}): string {
  let p = byId(id).path;
  for (const [k, v] of Object.entries(params)) p = p.replace(`:${k}`, encodeURIComponent(v));
  return p;
}
