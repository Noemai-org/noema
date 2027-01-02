import { classes } from "./Tag";

/** good: proven. bad: proven not to have happened. open: not known yet. */
export type Finding = "good" | "bad" | "open";
const FINDING: Record<Finding, string> = { good: "ok", bad: "bad", open: "un" };

export type ComparisonColumn = { name: string; /** Whose words these are, or how they were found. */ under: string };
export type ComparisonRow = { name: string; cells: readonly { words: string; finding?: Finding }[] };
type Three<T> = readonly [T, T, T];
type Props = { columns: Three<ComparisonColumn>; rows: readonly ComparisonRow[]; /** One last line for each column, such as when the grant was spent. */ foot?: Three<string> };

/** What the agent asked for, what was decided and sent, what the system really shows. The middle column is Decurrent’s, so it is the black one. On a phone each row is a block of three. */
export function Comparison({ columns, rows, foot }: Props) {
  return (
    <div className="triw">
      <table className="tri">
        <thead><tr><td />{columns.map((column) => <th key={column.name} scope="col"><b>{column.name}</b><i>{column.under}</i></th>)}</tr></thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.name}>
              <th scope="row">{row.name}</th>
              {row.cells.map((cell, i) => <td key={i} className={classes(i === 1 && "d", !cell.words && "no")} data-label={columns[i]?.name.split(",")[0]}><span>{cell.finding ? <span className={FINDING[cell.finding]}>{cell.words}</span> : cell.words}</span></td>)}
            </tr>
          ))}
          {foot ? <tr className="ft"><th scope="row" />{foot.map((words, i) => <td key={i} className={i === 1 ? "d" : undefined}>{words}</td>)}</tr> : null}
        </tbody>
      </table>
    </div>
  );
}
