// Loads what the developer portal renders from: the copy file, the generated contracts digest, and the portal's own data files (design v3.2 section 10).
import { readFileSync } from "node:fs";
import { generate } from "./gen-developer-data.mjs";

export function loadCopy(path = "developer/copy/developer.json") { return JSON.parse(readFileSync(path, "utf8")); }
export function loadData() {
  const contracts = generate("../contracts/schemas", "build/developer-data/contracts.json");
  const j = (p) => JSON.parse(readFileSync(p, "utf8"));
  const examples = {};
  for (const e of j("developer/data/examples.json").examples) examples[e.id] = e;
  return { apiVersion: "v1", contracts, scenarios: j("developer/data/starter-scenarios.json").scenarios, faults: j("developer/data/faults.json").faults, examples };
}
