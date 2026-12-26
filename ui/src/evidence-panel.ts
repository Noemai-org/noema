import { createElement as h } from "react";
import { ContractError, parseReconstructionV5, type ReconstructionV5SectionKind } from "./contract_types/operator.js";

const headings: Record<ReconstructionV5SectionKind, string> = {
  WHO: "Who", REQUEST: "Request", AMBIGUITY: "Clarification", RESOLUTION: "Resolution",
  OBSERVED_STATE: "Observed state", POLICY: "Policy", AUTHORITY: "Authority", DECISION: "Decision",
  ACTION: "Action", DOWNSTREAM_RESULT: "Downstream result", VERIFICATION: "Verification", EXPLANATION: "Explanation",
};

const decision: Record<string, string> = { ALLOW: "Allowed", CLARIFY: "Clarification needed", CONFIRM: "Confirmation needed", WAIT: "Waiting", ESCALATE: "Escalated", REJECT: "Rejected", UNKNOWN: "Unknown" };
const execution: Record<string, string> = { DISPATCHED: "Dispatched", ACKNOWLEDGED: "Acknowledged", OUTCOME_UNKNOWN: "Outcome unknown", REJECTED_BY_TARGET: "Rejected by target", REJECTED_STALE_VERSION: "Rejected due to stale version", FAILED_TERMINAL: "Failed" };
const grant: Record<string, string> = { VALID: "Valid", MISSING: "Missing", EXPIRED: "Expired", SPENT: "Spent", UNMATCHED: "Unmatched" };

// Values are mapped from the core's enums; unknown or absent values are not rendered.
function mapped(facts: Record<string, unknown>, field: string, labels: Record<string, string>, title: string) {
  const input = facts[field];
  return typeof input === "string" && Object.hasOwn(labels, input) ? `${title}: ${labels[input]}` : null;
}

function details(kind: ReconstructionV5SectionKind, facts: Record<string, unknown>): string[] {
  const out: (string | null)[] = [];
  if (kind === "RESOLUTION" && Number.isInteger(facts.candidate_count) && typeof facts.candidate_count === "number" && facts.candidate_count >= 0 && facts.candidate_count <= 20) out.push(`Candidates: ${facts.candidate_count}`);
  if (kind === "DECISION") out.push(mapped(facts, "decision_outcome", decision, "Decision"));
  if (kind === "ACTION") out.push(mapped(facts, "execution_state", execution, "Execution"), mapped(facts, "grant_state", grant, "Grant"));
  if (kind === "EXPLANATION" && typeof facts.text === "string") out.push(facts.text);
  return out.filter((text): text is string => text !== null);
}

// Authorization and the access Record must still be enforced by the core.
// This component remains unmounted until its audit-only boundary is integrated.
export function EvidencePanel({ reconstruction }: { reconstruction: unknown }) {
  let value;
  try {
    value = parseReconstructionV5(reconstruction); // A1681: the panel reads reconstruction.v5 (either mode)
  } catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "This evidence is unavailable.");
  }
  return h("section", { "aria-label": "Record" }, h("h2", null, "Record"),
    value.chain.verified ? h("p", { role: "status" }, "Record verified") : null,
    ...value.sections.map((section, index) => h("section", { key: index },
      h("h3", null, headings[section.kind]),
      ...section.items.flatMap((item, i) => details(section.kind, item.facts).map((text, j) => h("p", { key: `${i}-${j}` }, text))),
    )));
}
