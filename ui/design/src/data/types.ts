// The shapes the screens read. They describe what a screen shows, not what the backend sends.
// When the real backend is connected, one adapter turns its contract types into these (docs/07-contracts.md).
import type { ButtonKind } from "../parts/Button";
import type { ComparisonColumn, ComparisonGap, ComparisonRow } from "../parts/Comparison";
import type { ActionState } from "../parts/State";
import type { StepRow } from "../parts/Steps";
import type { OutcomeName } from "../parts/Tag";
import type { ScreenId } from "../routes";

export type ActButton = { label: string; kind: ButtonKind; /** Opens a screen. */ to?: ScreenId; /** What pressing it does. A note for the builder, never shown to a person. */ says?: string };
export type LinkText = { text: string; to?: ScreenId };
export type DetailRow = { key: string; text: string; /** A small line under it, as with a person and their job. */ under?: string; strong?: boolean; to?: ScreenId; mono?: boolean };
export type DetailGroup = { title: string; rows: DetailRow[]; link?: LinkText; note?: string };

/** Everything the One action page shows. */
export type ActionView = {
  id: string;
  title: string;
  summary: string;
  state: ActionState;
  /** What was decided, from the backend. Left out where the contract gives none: watched, expired, answered. */
  outcome?: OutcomeName;
  /** The sentence beside the state. */
  beside: string;
  buttons: ActButton[];
  columns: ComparisonColumn[];
  rows: ComparisonRow[];
  gaps: ComparisonGap[];
  steps: StepRow[];
  /** The stages that were not reached, in one sentence. */
  rest?: string;
  groups: DetailGroup[];
};
