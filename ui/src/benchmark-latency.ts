import { createElement as h } from "react";
import { ContractError, parseScorecardViewV1 } from "./contract_types/benchmark.js";
import { Brand, PageTitle, SCORECARD_WORDS as W, count, duration } from "./scorecard-words.js";

// Synthetic presentation slice. Do not mount until the conditional parser and
// bench-only static input/access boundary are integrated.
export function BenchmarkLatency({ scorecard: input }: { scorecard: unknown }) {
  let scorecard;
  try { scorecard = parseScorecardViewV1(input); }
  catch (error) {
    if (!(error instanceof ContractError)) throw error;
    return h("p", { role: "status" }, W.UNAVAILABLE);
  }
  // JSON numbers outside the safe-integer range may already have lost digits.
  // Refuse them rather than display a value that could differ from the source.
  for (const latency of Object.values(scorecard.tier3.latency_by_path)) {
    if ([latency.n, latency.p50_ms, latency.p95_ms, latency.p99_ms]
      .some((n) => n !== null && !Number.isSafeInteger(n))) {
      return h("p", { role: "status" }, W.UNAVAILABLE);
    }
  }
  const value = (n: number | null) => n === null ? W.NOT_AVAILABLE : count(n);
  const time = (n: number | null) => n === null ? `${W.NOT_AVAILABLE} ms` : duration(n);
  return h("section", { "aria-label": W.TITLE_LATENCY },
    h(PageTitle, { page: W.TITLE_LATENCY }), h("header", null, h(Brand, null)),
    h("h2", null, W.TITLE_LATENCY),
    h("ul", null, ...Object.entries(scorecard.tier3.latency_by_path).map(([path, latency]) =>
      h("li", { key: path }, path.toLowerCase().replaceAll("_", " "), ": ",
        W.COUNT, value(latency.n), W.MEDIAN, time(latency.p50_ms), "; ",
        W.P95, time(latency.p95_ms), "; ",
        W.P99, time(latency.p99_ms)))));
}
