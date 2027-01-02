// The shapes the screens read. They describe what a screen shows, not what the backend sends.
// When the real backend is connected, one adapter turns its contract types into these (docs/07-contracts.md).
import type { ButtonKind } from "../parts/Button";
import type { ComparisonColumn, ComparisonRow } from "../parts/Comparison";
import type { StepRow } from "../parts/Steps";
import type { Tone } from "../parts/Tag";
import type { ScreenId } from "../routes";
import type { ActionState, Mode, OutcomeName } from "./outcomes";

export type ActButton = { label: string; kind: ButtonKind; /** Opens a screen. */ to?: ScreenId; /** What pressing it does. A note for the builder, never shown to a person. */ says?: string };
export type FactRow = { name: string; words: string; /** A quieter line under it. */ under?: string; to?: ScreenId; mono?: boolean };
export type SideBox = { title: string; /** Only for what Decurrent itself proved or told the agent. */ dark?: boolean; facts?: readonly FactRow[]; text?: readonly string[]; link?: { text: string; to: ScreenId } };

/** Everything the One action page shows. */
export type ActionView = {
  id: string;
  title: string;
  summary: string;
  state: ActionState;
  /** What was decided, from the backend. Left out where the contract gives none: watched, expired, answered. */
  outcome?: OutcomeName;
  /** Only when nothing could have been sent, because the operation is in Shadow. */
  mode?: Extract<Mode, "SHADOW">;
  notice?: { tone: Tone; title: string; text: string };
  buttons: readonly ActButton[];
  columns: readonly [ComparisonColumn, ComparisonColumn, ComparisonColumn];
  rows: readonly ComparisonRow[];
  foot?: readonly [string, string, string];
  /** All nine, in order. */
  steps: readonly StepRow[];
  boxes: readonly SideBox[];
};
