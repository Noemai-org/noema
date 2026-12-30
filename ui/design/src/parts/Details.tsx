import type { ReactNode } from "react";
import type { Look } from "../styles/tokens";
import css from "./Details.module.css";

type Props = {
  rows: { key: string; value: ReactNode }[];
  width?: number;
  /** `label=` in a layout file: where the values start. */
  label?: number;
  pad?: number;
  /** `style=` in a layout file. */
  look?: Look;
  /** `values=` in a layout file, when the values have a style of their own. */
  valueLook?: Look;
};

/** Names on the left, values on the right, a hairline between rows. */
export function Details({ rows, width, label = 150, pad = 9, look = "ui", valueLook = look }: Props) {
  return (
    <dl className={css.list} style={{ width }}>
      {rows.map((row, i) => (
        <div key={row.key} className={css.row} style={{ paddingTop: i ? pad - 1 : pad, paddingBottom: pad }}>
          <dt className={`${css.key} ${look}`} style={{ width: label - 12 }}>{row.key}</dt>
          <dd className={`${css.value} ${valueLook}`}>{row.value}</dd>
        </div>
      ))}
    </dl>
  );
}
