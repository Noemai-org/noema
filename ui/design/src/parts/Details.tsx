import type { ReactNode } from "react";
import type { Look } from "../styles/tokens";

type Props = {
  rows: { key: string; value: ReactNode }[];
  /** Where the values start, in px. It gets smaller by itself in a narrow place. */
  label?: number;
  pad?: number;
  look?: Look;
  /** When the values have a style of their own. */
  valueLook?: Look;
};

/** Names on the left, values on the right, a hairline between rows. */
export function Details({ rows, label = 150, pad = 9, look = "ui", valueLook = look }: Props) {
  return (
    <dl className={`kv ${look}`} style={{ ["--lw" as string]: `${label}px`, ["--kp" as string]: `${pad}px` }}>
      {rows.map((row) => <div key={row.key}><dt>{row.key}</dt><dd className={valueLook}>{row.value}</dd></div>)}
    </dl>
  );
}
