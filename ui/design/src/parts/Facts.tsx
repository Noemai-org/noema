import type { ReactNode } from "react";
import { classes } from "./Tag";

export type Fact = { name: string; value: ReactNode; /** A quieter line under it. */ under?: string };

/** Names on the left, values on the right, a hairline between rows. */
export function Facts({ rows }: { rows: Fact[] }) {
  return <dl className="facts">{rows.map((row) => <div key={row.name}><dt>{row.name}</dt><dd>{row.value}{row.under ? <i>{row.under}</i> : null}</dd></div>)}</dl>;
}

const MARK = { amber: "am", green: "gr", red: "re", words: "wd" } as const;
export type Figure = { name: string; value: string; under?: string; /** `words` when the value is a word and not a number. */ mark?: keyof typeof MARK };

/** Three to five figures in a row. Every one comes from the record, and the page works none of them out. */
export function Figures({ items }: { items: Figure[] }) {
  return <dl className={`nums n${items.length}`}>{items.map((item) => <div key={item.name}><dt>{item.name}</dt><dd className={classes(item.mark && MARK[item.mark]) || undefined}>{item.value}</dd>{item.under ? <dd className="sm">{item.under}</dd> : null}</div>)}</dl>;
}
