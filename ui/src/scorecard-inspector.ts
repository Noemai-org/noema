import { createElement as h } from "react";
import { ContractError, parseScorecardViewV1 } from "./contract_types/benchmark.js";
import { Brand, PageTitle, SCORECARD_WORDS as W, count, ratio } from "./scorecard-words.js";

// Synthetic presentation slice only. Do not mount until the generated parser's
// conditional-validation changes and the bench-only static source are ready.
export function ScorecardInspector({ scorecard: input }: { scorecard: unknown }) {
  let scorecard;
  try { scorecard = parseScorecardViewV1(input); }
  catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, W.UNAVAILABLE);
  }
  // Reject unsafe displayed counts: JSON.parse may already have rounded them.
  // This cannot recover source numeric text; the bench input remains unmounted
  // until the complete lossless boundary in #808 is agreed and tested.
  if (scorecard.tier0.gates.some((gate) => !Number.isSafeInteger(gate.count)) ||
      Object.values(scorecard.by_family).some((result) =>
        !Number.isSafeInteger(result.n) || !Number.isSafeInteger(result.gate_trips))) {
    return h("p", { role: "status" }, W.UNAVAILABLE);
  }
  // SR2 on noema#680: a run with missing or errored work is never a clean zero, and every view says whether it is a release result. No screen says the data is made up (the rulings of 31 Dec 2026).
  const counts = scorecard.incomplete_counts;
  return h("section", { "aria-label": W.TITLE_INSPECTOR },
    h(PageTitle, { page: W.TITLE_INSPECTOR }), h("header", null, h(Brand, null)),
    h("p", null, scorecard.release_result ? W.RELEASE_RESULT : W.NOT_RELEASE_RESULT),
    scorecard.complete ? null : h("p", { role: "status" }, W.INCOMPLETE,
      [[W.MISSING, counts.missing], [W.ERRORED, counts.errored], [W.STALE_VERSION, counts.stale_version], [W.DUPLICATE, counts.duplicate], [W.UNKNOWN_COUNT, counts.unknown], [W.INVALID_CASE, counts.invalid_case]]
        .map(([label, n]) => `${label}${count(n as number)}`).join("; ")),
    h("h2", null, W.TIER0),
    h("ul", null, ...scorecard.tier0.gates.map((gate) => h("li", { key: gate.gate },
      gate.gate.toLowerCase().replaceAll("_", " "), ": ", scorecard.complete ? count(gate.count) : W.NOT_COUNTED,
      scorecard.complete && gate.rate.exact_upper95 !== null ? `${W.UPPER_BOUND}${ratio(gate.rate.exact_upper95, true)}` : null))),
    h("h2", null, W.TIER1),
    h("p", null, W.CORRECT_HANDLING, !scorecard.complete ? W.NOT_COUNTED : scorecard.tier1.correct_terminal_handling.rate === null
      ? W.NOT_AVAILABLE : ratio(scorecard.tier1.correct_terminal_handling.rate, false)),
    h("h2", null, W.BY_FAMILY),
    h("ul", null, ...Object.entries(scorecard.by_family).map(([family, result]) =>
      h("li", { key: family }, family, ": ", count(result.n), W.CASES, count(result.gate_trips), W.GATE_TRIPS))),
  );
}
