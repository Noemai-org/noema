import type { Color } from "../styles/tokens";
import { Text } from "./Text";

export type ComparisonColumn = { name: string; under: string };
export type ComparisonRow = { name: string; cells: { words: string; tone?: Color }[] };
/** Stands where a column has nothing to show, and says why. Never leave the cells blank instead. */
export type ComparisonGap = { column: number; tone: "amber" | "red" | "neutral"; title: string; text: string };

type Props = { caption: string; columns: ComparisonColumn[]; rows: ComparisonRow[]; gaps?: ComparisonGap[]; /** The share of the width each column gets. */ widths?: number[] };

/** What the agent asked for, what was decided, what the system really shows. On a phone each row becomes a card. */
export function Comparison({ caption, columns, rows, gaps = [], widths = [150, 300, 340, 354] }: Props) {
  const all = widths.reduce((a, b) => a + b, 0);
  const gapAt = (column: number) => gaps.find((gap) => gap.column === column);
  return (
    <div className="tbl-box">
      <div className="cmp-box">
        <table className="cmp">
          <caption className="visually-hidden">{caption}</caption>
          <colgroup>{widths.map((w, i) => <col key={i} style={{ width: `${((w / all) * 100).toFixed(1)}%` }} />)}</colgroup>
          <thead>
            <tr>
              <th><span className="visually-hidden">What</span></th>
              {columns.map((column) => <th key={column.name} scope="col"><span className="ui-strong">{column.name}</span><span className="small c-faded">{column.under}</span></th>)}
            </tr>
          </thead>
          <tbody>
            {rows.map((row, r) => (
              <tr key={row.name}>
                <th scope="row">{row.name}</th>
                {columns.map((column, i) => {
                  const gap = gapAt(i);
                  if (gap) return r ? null : <td key={column.name} rowSpan={rows.length} className={`gone notice-${gap.tone}`}><strong className="read-strong">{gap.title}</strong><p className="ui">{gap.text}</p></td>;
                  const cell = row.cells[i];
                  return <td key={column.name} data-label={column.name}><Text as="span" look={i ? "read-strong" : "read"} tone={cell?.tone}>{cell?.words}</Text></td>;
                })}
              </tr>
            ))}
          </tbody>
        </table>
        {gaps.map((gap) => (
          <div key={gap.column} className={`gone-narrow notice-${gap.tone}`} data-again>
            <span className="small c-faded">{columns[gap.column]?.name}</span><strong className="read-strong">{gap.title}</strong><p className="ui">{gap.text}</p>
          </div>
        ))}
      </div>
    </div>
  );
}
