// DPT-02 (REQ-DPT-002; design v3.2 section 10): the developer portal's schema browser is generated from /contracts/schemas, never typed by hand.
// It keeps structure only (names, types, enums, bounds, required). Descriptions and $id values are not copied: they hold repository names the brand rule keeps off every screen (design 11B).
// A structural string that holds the repository's own name stops the build instead of being dropped, so the problem is seen and ruled on.
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";

export const CURATED = [
  "action-proposal.v1", "proposal-reply.v1", "errors.v5", "pack.v3", "capability-descriptor.v3", "execution-receipt.v1",
  "record-event.v6", "console-action-detail.v1", "connector-qualification-record.v1", "action-connector.v1", "agent-key-list.v1",
];

const leaf = (ref) => String(ref).split("/").pop();
function typeOf(s) {
  if (!s) return "any";
  if (s.$ref) return leaf(s.$ref);
  if (s.enum) return "enum";
  if (s.oneOf) return s.oneOf.map(typeOf).join(" or ");
  if (s.allOf) return s.allOf.map(typeOf).join(" and ");
  if (s.type === "array") return `array of ${typeOf(s.items)}`;
  return s.type ?? "any";
}
function field(name, s, required) {
  const f = { name, type: typeOf(s), required };
  if (s?.enum) f.enum = s.enum;
  for (const k of ["minimum", "maximum", "minLength", "maxLength", "minItems", "maxItems"]) if (s?.[k] !== undefined) f[k] = s[k];
  return f;
}
function digestObject(s) {
  const req = new Set(s.required ?? []);
  return Object.entries(s.properties ?? {}).map(([n, p]) => field(n, p, req.has(n)));
}
export function digest(name, schema) {
  const out = { name, required: schema.required ?? [], properties: digestObject(schema), defs: {} };
  for (const [d, s] of Object.entries(schema.$defs ?? {})) {
    if (s.enum) out.defs[d] = { enum: s.enum };
    else if (s.properties) out.defs[d] = { properties: digestObject(s) };
  }
  return out;
}
function guard(value, where) {
  if (typeof value === "string" && /noema/i.test(value)) throw new Error(`the repository's own name appears in structural data at ${where}: ${value.slice(0, 40)}`);
  if (value && typeof value === "object") for (const [k, v] of Object.entries(value)) { guard(k, `${where}.${k}`); guard(v, `${where}.${k}`); }
}
export function generate(schemaDir, outFile) {
  const all = {};
  for (const n of CURATED) {
    const d = digest(n, JSON.parse(readFileSync(`${schemaDir}/${n}.json`, "utf8")));
    guard(d, n);
    all[n] = d;
  }
  mkdirSync(outFile.replace(/\/[^/]*$/, ""), { recursive: true });
  writeFileSync(outFile, JSON.stringify(all, null, 1) + "\n");
  return all;
}
if (process.argv[1]?.endsWith("gen-developer-data.mjs")) generate("../contracts/schemas", "build/developer-data/contracts.json");
