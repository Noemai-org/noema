import { createElement as h, type ReactNode } from "react";
import { Brand as SharedBrand } from "./shared/parts/index.js";
import { BRAND_ASSETS } from "./shared/frame.js";

// The copy file of the benchmark screens (UI-05; the Architect's rulings of 31 Dec 2026): every word the inspector and the latency panel show is here, by key, so a re-skin changes no behaviour. The screens name the
// product Decurrent. No word says the data is made up: fixtures and tests keep their own label, a screen does not.
export const SCORECARD_WORDS = {
  PRODUCT: "Decurrent",
  SURFACE: "Benchmark",
  TITLE_INSPECTOR: "Benchmark scorecard",
  TITLE_LATENCY: "Latency by path",
  UNAVAILABLE: "This scorecard is unavailable.",
  RELEASE_RESULT: "Release result.",
  NOT_RELEASE_RESULT: "Not a release result.",
  INCOMPLETE: "Incomplete run. ",
  MISSING: "missing: ",
  ERRORED: "errored: ",
  STALE_VERSION: "stale version: ",
  DUPLICATE: "duplicate: ",
  UNKNOWN_COUNT: "unknown: ",
  INVALID_CASE: "invalid: ",
  NOT_COUNTED: "not counted (incomplete run)",
  NOT_AVAILABLE: "Not available",
  TIER0: "Tier 0",
  TIER1: "Tier 1",
  BY_FAMILY: "By family",
  UPPER_BOUND: "; upper bound: ",
  CORRECT_HANDLING: "Correct terminal handling: ",
  CASES: " cases; ",
  GATE_TRIPS: " gate trips",
  COUNT: "Count: ",
  MEDIAN: "; median: ",
  P95: "95th percentile: ",
  P99: "99th percentile: ",
} as const;

/** The Brand part of the benchmark pages is the shared one (11B), copied from ui/shared/src by scripts/copy-shared.mjs: the logo, the name and the surface, linking home. */
export function Brand(): ReactNode {
  return h(SharedBrand, { home: "/", logoSrc: BRAND_ASSETS.logo, logoReversedSrc: BRAND_ASSETS.logoReversed, name: SCORECARD_WORDS.PRODUCT, surface: SCORECARD_WORDS.SURFACE });
}

/** The title of a page: the product name after the page's own. */
export function PageTitle({ page }: { page: string }): ReactNode {
  return h("title", null, `${page} · ${SCORECARD_WORDS.PRODUCT}`);
}

const UNITS: ReadonlyArray<readonly [string, number]> = [["ms", 1], ["s", 1000], ["min", 60000], ["h", 3600000]];

const up1 = (v: number): number => Math.ceil(v * 10 - 1e-9) / 10; // one place, rounded UP: a shortened figure is never smaller than the exact one

/** A duration in milliseconds with at most four digits in all, so that no run of five digits is printed (a decimal point does not break a run): exact below ten thousand milliseconds, else the largest unit that keeps
 * three digits before the point and one after: 34500 is "34.5 s". Beyond 999 hours it says so. */
export function duration(ms: number): string {
  if (ms < 10000) return `${ms} ms`;
  let i = 1;
  while (i < UNITS.length - 1 && up1(ms / UNITS[i]![1]) >= 1000) i += 1;
  const [unit, size] = UNITS[i]!;
  const v = up1(ms / size);
  return v >= 1000 ? `over 999 ${unit}` : `${v.toFixed(1)} ${unit}`;
}

/** A count with at most four digits in all: exact below ten thousand, else in thousands or millions to one place, rounded up ("12.0 thousand"). */
export function count(n: number): string {
  if (n < 10000) return String(n);
  if (up1(n / 1000) < 1000) return `${up1(n / 1000).toFixed(1)} thousand`;
  return up1(n / 1000000) < 1000 ? `${up1(n / 1000000).toFixed(1)} million` : "over 999 million";
}

/** A rate or bound between 0 and 1 to three places (four digits with the leading zero, so no run of five). An upper bound rounds UP, never down, so that the shortened figure is never more hopeful than the exact one. */
export function ratio(x: number, up: boolean): string {
  const scaled = x * 1000;
  const r = up ? Math.ceil(scaled - 1e-9) : Math.round(scaled);
  return (r / 1000).toFixed(3);
}
