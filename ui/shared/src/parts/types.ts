import { createElement as h, type ReactNode } from "react";

// Layer 2 of design v3.3 section 11A: the shared parts. A part takes data and words as inputs and renders them; it holds no sentence, no colour and no size of its own (tokens.css and parts.css hold the look).
// Every part has the states of the design: normal, loading, empty, partly unavailable, stale, denied, refused, held, unknown and long-running; "narrow" is the layout's, which wraps without a breakpoint.
export const PART_STATES = ["normal", "loading", "empty", "partial", "stale", "denied", "refused", "held", "unknown", "running"] as const;
export type PartState = (typeof PART_STATES)[number];

/** What a part says for each state other than normal, and where the person goes next: a state is never a dead end (E34), so `next` is required. */
export interface StateWords {
  loading: string; empty: string; partial: string; stale: string; denied: string; refused: string; held: string; unknown: string; running: string;
  next: { label: string; href: string };
}
export interface Stateful { state?: PartState; stateWords: StateWords }

/** The frame of every part: in the normal state the body; in any other, the state's words and the way on, in an element whose role says how urgent it is. */
export function shell(className: string, p: Stateful, body: () => ReactNode, extra?: Record<string, unknown>): ReactNode {
  const state = p.state ?? "normal";
  if (state === "normal") return h("section", { className: `ds-part ${className}`, ...extra }, body());
  const urgent = state === "denied" || state === "refused" || state === "held" || state === "unknown";
  return h("section", { className: `ds-part ${className} ds-state ds-state-${state}`, role: urgent ? "alert" : "status", "aria-busy": state === "loading" || state === "running" ? "true" : undefined, ...extra },
    h("p", { className: "ds-state-words" }, p.stateWords[state]),
    h("a", { className: "ds-link", href: p.stateWords.next.href }, p.stateWords.next.label));
}

/** A count that never prints a run of five digits (E42): exact to 9999, then "9999+". */
export const shown = (n: number): string => (n > 9999 ? "9999+" : String(n));

/** A word with a count in it: the copy file writes `{n}` where the count goes. */
export const withCount = (words: string, n: number): string => words.replace("{n}", shown(n));
