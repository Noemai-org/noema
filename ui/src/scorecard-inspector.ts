import { createElement as h } from "react";
import { ContractError, parseScorecardViewV1 } from "./contract_types/benchmark.js";

// Synthetic presentation slice only. Do not mount until the generated parser's
// conditional-validation changes and the bench-only static source are ready.
export function ScorecardInspector({ scorecard: input }: { scorecard: unknown }) {
  let scorecard;
  try { scorecard = parseScorecardViewV1(input); }
  catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, "This scorecard is unavailable.");
  }
  // Reject unsafe displayed counts: JSON.parse may already have rounded them.
  // This cannot recover source numeric text; the bench input remains unmounted
  // until the complete lossless boundary in #808 is agreed and tested.
  if (scorecard.tier0.gates.some((gate) => !Number.isSafeInteger(gate.count)) ||
      Object.values(scorecard.by_family).some((result) =>
        !Number.isSafeInteger(result.n) || !Number.isSafeInteger(result.gate_trips))) {
    return h("p", { role: "status" }, "This scorecard is unavailable.");
  }
  // SR2 on noema#680: a run with missing or errored work is never a clean zero, and every view says it is a synthetic view and whether it is a release result (AGENTS section 10).
  const counts = scorecard.incomplete_counts;
  return h("section", { "aria-label": "Benchmark scorecard" },
    h("p", null, "SYNTHETIC view. ", scorecard.release_result ? "Release result." : "Not a release result."),
    scorecard.complete ? null : h("p", { role: "status" }, "Incomplete run. ",
      `missing: ${counts.missing}; errored: ${counts.errored}; stale version: ${counts.stale_version}; duplicate: ${counts.duplicate}; unknown: ${counts.unknown}; invalid: ${counts.invalid_case}`),
    h("h2", null, "Tier 0"),
    h("ul", null, ...scorecard.tier0.gates.map((gate) => h("li", { key: gate.gate },
      gate.gate.toLowerCase().replaceAll("_", " "), ": ", scorecard.complete ? String(gate.count) : "not counted (incomplete run)",
      scorecard.complete && gate.rate.exact_upper95 !== null ? `; upper bound: ${String(gate.rate.exact_upper95)}` : null))),
    h("h2", null, "Tier 1"),
    h("p", null, "Correct terminal handling: ", !scorecard.complete ? "not counted (incomplete run)" : scorecard.tier1.correct_terminal_handling.rate === null
      ? "Not available" : String(scorecard.tier1.correct_terminal_handling.rate)),
    h("h2", null, "By family"),
    h("ul", null, ...Object.entries(scorecard.by_family).map(([family, result]) =>
      h("li", { key: family }, family, ": ", String(result.n), " cases; ", String(result.gate_trips), " gate trips"))),
  );
}
