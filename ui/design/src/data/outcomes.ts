import type { Tone } from "../parts/Tag";
import { say } from "../words";

type Look = { words: string; tone: Tone };

/** What was decided. One of these four, and always from the backend. */
export type OutcomeName = "EXECUTE" | "REFUSE" | "HOLD" | "HANDOFF";
export const OUTCOMES: Record<OutcomeName, Look> = {
  EXECUTE: { words: say("console-action.execute"), tone: "plain" },
  REFUSE: { words: say("console-action.refuse"), tone: "red" },
  HOLD: { words: say("console-action.hold"), tone: "rust" },
  HANDOFF: { words: say("console-action.handoff"), tone: "rust" },
};

/** How an action ended, or where it is now. These ten and no others. Only a read-back makes one green. */
export type ActionState = "happened" | "did-not-happen" | "unknown" | "refused" | "waiting" | "in-progress" | "handed-off" | "expired" | "answered" | "watched";
export const STATES: Record<ActionState, Look> = {
  happened: { words: say("console-action.verified-happened"), tone: "green" },
  "did-not-happen": { words: say("console-action.verified-did-not-happen"), tone: "red" },
  unknown: { words: say("console-action.sent-result-unknown"), tone: "amber" },
  refused: { words: say("console-action.refused-nothing-sent"), tone: "red" },
  waiting: { words: say("console-action.waiting-for-a-persons-yes"), tone: "rust" },
  "in-progress": { words: say("console-action.in-progress"), tone: "plain" },
  "handed-off": { words: say("console-action.handed-off-nothing-sent"), tone: "rust" },
  expired: { words: say("console-action.expired-nothing-sent"), tone: "plain" },
  answered: { words: say("console-action.answered-nothing-to-change"), tone: "plain" },
  watched: { words: say("console-action.watched-only-nothing-sent"), tone: "plain" },
};

/** How far an operation may go in one system. Never a property of an agent. */
export type Mode = "OFF" | "READ" | "SHADOW" | "ASSISTED" | "GOVERNED";
export const MODES: Record<Mode, Look> = {
  OFF: { words: say("console-readiness.off"), tone: "plain" },
  READ: { words: say("console-readiness.read"), tone: "plain" },
  SHADOW: { words: say("console-action.shadow"), tone: "plain" },
  ASSISTED: { words: say("console-readiness.assisted"), tone: "rust" },
  GOVERNED: { words: say("console-readiness.governed"), tone: "green" },
};
