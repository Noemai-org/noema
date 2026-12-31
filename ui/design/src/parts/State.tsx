import type { CSSProperties } from "react";
import { color, type Color } from "../styles/tokens";
import css from "./State.module.css";

/** How an action ended, or where it is now. These twelve and no others. */
export type ActionState = "happened" | "unknown" | "refused" | "did-not-happen" | "waiting" | "watched" | "committed" | "held" | "in-progress" | "handed-off" | "expired" | "answered";

type Look = { words: string; ink: Color; ground: Color; edge?: Color };

export const STATES: Record<ActionState, Look> = {
  happened: { words: "Verified: happened", ink: "green", ground: "green-tint" },
  unknown: { words: "Sent, result unknown", ink: "amber", ground: "amber-tint" },
  refused: { words: "Refused, nothing sent", ink: "red", ground: "red-tint" },
  "did-not-happen": { words: "Verified: did not happen", ink: "ink", ground: "white", edge: "ink" },
  waiting: { words: "Waiting for a person", ink: "ink", ground: "white", edge: "control-line" },
  watched: { words: "Watched only, nothing sent", ink: "faded", ground: "ink-tint" },
  committed: { words: "Committed, not sent", ink: "ink", ground: "ink-tint" },
  held: { words: "Held, nothing sent", ink: "amber", ground: "amber-tint" },
  "in-progress": { words: "In progress", ink: "ink", ground: "ink-tint" },
  "handed-off": { words: "Handed off, nothing sent", ink: "ink", ground: "white", edge: "control-line" },
  expired: { words: "Expired, nothing sent", ink: "faded", ground: "ink-tint" },
  answered: { words: "Answered, nothing to change", ink: "ink", ground: "ink-tint" },
};

export function StateIcon({ state, size = 14, tone, ground }: { state: ActionState; size?: number; tone?: Color; ground?: Color }) {
  const ink = color(tone ?? STATES[state].ink);
  const back = color(ground ?? STATES[state].ground);
  const line = { fill: "none", stroke: ink, strokeWidth: 1.5, strokeLinecap: "round", strokeLinejoin: "round" } as const;
  return (
    <svg className={css.icon} width={size} height={size} viewBox="0 0 16 16" aria-hidden="true">
      {state === "happened" && <><circle cx="8" cy="8" r="7" fill={ink} /><path d="M4.9 8.3L7.05 10.4L11.1 5.8" fill="none" stroke={back} strokeWidth={1.75} strokeLinecap="round" strokeLinejoin="round" /></>}
      {state === "unknown" && <><path d="M8 1.25L14.75 8L8 14.75L1.25 8Z" {...line} /><path d="M6.35 6.6A1.7 1.7 0 1 1 8.75 8.1C8.2 8.4 8 8.7 8 9.2" {...line} /><circle cx="8" cy="11.15" r=".95" fill={ink} /></>}
      {state === "refused" && <path d="M1.75 8A6.25 6.25 0 1 1 14.25 8A6.25 6.25 0 1 1 1.75 8ZM5.7 5.7L10.3 10.3M10.3 5.7L5.7 10.3" {...line} />}
      {state === "did-not-happen" && <><rect x="1" y="1" width="14" height="14" rx="2.5" fill={ink} /><path d="M5.25 8A2.75 4 0 1 1 10.75 8A2.75 4 0 1 1 5.25 8Z" fill="none" stroke={back} strokeWidth={1.75} /></>}
      {state === "waiting" && <path d="M5.4 4.9A2.6 2.6 0 1 1 10.6 4.9A2.6 2.6 0 1 1 5.4 4.9ZM2.75 14C2.75 11.2 5 9.9 8 9.9S13.25 11.2 13.25 14" {...line} />}
      {state === "watched" && <circle cx="8" cy="8" r="6.4" {...line} strokeLinecap="butt" strokeDasharray="2.4 2.4" />}
      {state === "committed" && <><circle cx="8" cy="8" r="6.4" {...line} /><path d="M8 4.4V8L10.4 9.5" {...line} /></>}
      {state === "held" && <><circle cx="8" cy="8" r="6.4" {...line} /><path d="M6.4 5.7V10.3M9.6 5.7V10.3" {...line} /></>}
      {state === "in-progress" && <><circle cx="8" cy="8" r="6.4" {...line} opacity={0.3} /><path d="M8 1.6A6.4 6.4 0 0 1 14.4 8" {...line} /><circle cx="8" cy="8" r="2" fill={ink} /></>}
      {state === "handed-off" && <path d="M1.5 8H10.4M7.4 4.9L10.5 8L7.4 11.1M14 3.2V12.8" {...line} />}
      {state === "expired" && <><circle cx="8" cy="8" r="6.4" {...line} /><path d="M8 4.4V8H5.2" {...line} /></>}
      {state === "answered" && <path d="M2 3.2H14V11H7.6L4.6 13.8V11H2Z" {...line} />}
    </svg>
  );
}

export function State({ state, big }: { state: ActionState; big?: boolean }) {
  const look = STATES[state];
  const style: CSSProperties = { color: color(look.ink), background: color(look.ground), borderColor: look.edge ? color(look.edge) : "transparent" };
  return <span className={`${css.state} ${big ? `${css.big} read-strong` : "small-strong"}`} style={style}><StateIcon state={state} size={big ? 20 : 14} />{look.words}</span>;
}
