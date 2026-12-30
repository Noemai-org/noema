import css from "./Steps.module.css";
import { Text } from "./Text";
import { color, type Color } from "../styles/tokens";

/** The ten steps, always in this order and with these names. */
export const STEP_NAMES = ["Request", "Identity", "Target", "Decision", "Confirm", "Grant", "Commit", "Dispatch", "Verify", "Receipt"] as const;
export type StepName = (typeof STEP_NAMES)[number];

/** checked: before anything left. sent: the one send. read: what we read back. */
export type StepKind = "checked" | "sent" | "read" | "refused" | "unsettled";
const BAR: Record<StepKind, Color> = { checked: "soft-line", sent: "ink", read: "rust", refused: "red", unsettled: "amber-bright" };

export type StepRow = { time: string; name: StepName; what: string; by: string; kind: StepKind };

export function Steps({ rows, rest, width = 780 }: { rows: StepRow[]; /** Says what was not reached, and why. */ rest?: string; width?: number }) {
  return (
    <div style={{ width }}>
      <ol>
        {rows.map((row) => (
          <li key={row.name} className={`${css.step} ${row.what.length < 78 ? "" : css.tall}`} style={{ ["--bar" as string]: color(BAR[row.kind]) }}>
            <Text as="span" look="mono" tone="faded" className={css.time}>{row.time}</Text>
            <Text as="span" look="ui-strong" className={css.name}>{row.name}</Text>
            <Text as="span" className={css.what}>{row.what}</Text>
            <Text as="span" look="small" tone="faded" className={css.by}>{row.by}</Text>
          </li>
        ))}
      </ol>
      {rest ? <div className={css.rest}><Text tone="faded" width={width - 60}>{rest}</Text></div> : null}
    </div>
  );
}
