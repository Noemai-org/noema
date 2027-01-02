// UI-08 CONSOLE-5 (REQ-UI-003, A1903): the page's view of console-definitions.v1: every figure's definition in plain words, by its id. The id is the link target of a figure.
import { getParsed, type Loaded } from "./fetching.js";
import { closed, label } from "./session.js";
import { metricId, plain } from "./measure.js";

export type Definition = { id: string; name: string; section: string; definition: string; computability: "COMPUTABLE" | "COMPUTABLE_WITH_CAVEAT" | "NOT_COMPUTABLE" };
export type Definitions = { items: Definition[]; byId: Map<string, Definition> };

export function parseDefinitions(v: unknown): Definitions | undefined {
  if (!closed(v, ["schema_version", "items"]) || v["schema_version"] !== "1.0" || !Array.isArray(v["items"]) || v["items"].length < 1 || v["items"].length > 100) return undefined;
  const items: Definition[] = [];
  const byId = new Map<string, Definition>();
  for (const it of v["items"]) {
    if (!closed(it, ["metric_id", "name", "section", "definition", "computability"]) || !metricId(it["metric_id"]) || !label(it["name"], 80) || !label(it["section"], 80) || !plain(it["definition"])) return undefined;
    const c = it["computability"];
    if ((c !== "COMPUTABLE" && c !== "COMPUTABLE_WITH_CAVEAT" && c !== "NOT_COMPUTABLE") || byId.has(it["metric_id"])) return undefined;
    const d: Definition = { id: it["metric_id"], name: it["name"], section: it["section"], definition: it["definition"], computability: c };
    items.push(d);
    byId.set(d.id, d);
  }
  return { items, byId };
}

export const definitionsPath = "/console/v1/definitions";
export const loadDefinitions = (f: typeof fetch): Promise<Loaded<Definitions>> => getParsed(f, definitionsPath, parseDefinitions, false);
