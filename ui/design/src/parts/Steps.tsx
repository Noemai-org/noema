/** The nine stages of `console-action-detail.v1`, always all nine, in this order and with these names. */
export const STEP_NAMES = ["Request", "Understanding", "Evidence", "Decision", "Approval", "Grant", "Action", "Outcome", "Proof"] as const;
export type StepName = (typeof STEP_NAMES)[number];

/** done. wait: it waits here. stop: it ended here. open: sent, and not known. proven: read back. skip: not reached, or doesn’t apply. */
export type StepKind = "done" | "wait" | "stop" | "open" | "proven" | "skip";
const KIND: Record<StepKind, string> = { done: "done", wait: "wait", stop: "stop", open: "unk", proven: "ok", skip: "skip" };

export type StepRow = { kind: StepKind; what: string; /** Who or what did it. */ by?: string; time?: string };

/** One row for each stage, in order. A stage that wasn’t reached stays in the list and says why. */
export function Steps({ rows }: { rows: readonly StepRow[] }) {
  return (
    <ol className="nine">
      {rows.map((row, i) => <li key={STEP_NAMES[i]} className={KIND[row.kind]}><b>{STEP_NAMES[i]}</b><p>{row.what}</p><span className="f">{row.by}</span><time className="m">{row.time}</time></li>)}
    </ol>
  );
}

const END = { waits: "n", happened: "g", stopped: "x", open: "a", person: "" } as const;

/** The nine stages as nine small bars, for a list: how far one request has got, and how it stands there. */
export function Track({ stage, end }: { /** 1 to 9. */ stage: number; end: keyof typeof END }) {
  return (
    <span className="track" role="img" aria-label={`Stage ${stage} of 9`}>
      {STEP_NAMES.map((name, i) => <i key={name} className={i < stage - 1 ? "on" : i === stage - 1 ? `at ${END[end]}`.trim() : ""} />)}
    </span>
  );
}
