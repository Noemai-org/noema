import { color, type Color } from "../styles/tokens";

/** The nine stages of `console-action-detail.v1`, always in this order and with these names. */
export const STEP_NAMES = ["Request", "Understanding", "Evidence", "Decision", "Approval", "Grant", "Action", "Outcome", "Proof"] as const;
export type StepName = (typeof STEP_NAMES)[number];

/** checked: before anything left. sent: the one send. read: what we read back. */
export type StepKind = "checked" | "sent" | "read" | "refused" | "unsettled";
const BAR: Record<StepKind, Color> = { checked: "soft-line", sent: "ink", read: "rust", refused: "red", unsettled: "amber-bright" };

export type StepRow = { time: string; name: StepName; what: string; by: string; kind: StepKind };

export function Steps({ rows, rest }: { rows: StepRow[]; /** Says what was not reached, and why. */ rest?: string }) {
  return (
    <div className="tbl-box">
      <ol className="steps">
        {rows.map((row) => (
          <li key={row.name} style={{ ["--bar" as string]: color(BAR[row.kind]) }}>
            <span className="mono c-faded">{row.time}</span>
            <strong className="ui-strong">{row.name}</strong>
            <span className="ui">{row.what}</span>
            <span className="small c-faded by">{row.by}</span>
          </li>
        ))}
        {rest ? <li className="rest ui c-faded">{rest}</li> : null}
      </ol>
    </div>
  );
}
