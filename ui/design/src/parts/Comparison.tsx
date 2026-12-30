import type { Color } from "../styles/tokens";
import css from "./Comparison.module.css";
import { Text } from "./Text";

export type ComparisonColumn = { name: string; under: string };
export type ComparisonRow = { name: string; cells: { words: string; tone?: Color }[] };
/** Stands where a column has nothing to show, and says why. Never leave the cells blank instead. */
export type ComparisonGap = { column: number; tone: "amber" | "red" | "neutral"; title: string; text: string };

type Props = { caption: string; columns: ComparisonColumn[]; rows: ComparisonRow[]; gaps?: ComparisonGap[]; widths?: number[] };

const TITLE_TONE: Record<ComparisonGap["tone"], Color> = { amber: "amber", red: "red", neutral: "ink" };
const LOOKS = ["read", "read-strong", "read-strong"] as const;

/** What the agent asked for, what was decided, what the system really shows. The signature of the product. */
export function Comparison({ caption, columns, rows, gaps = [], widths = [150, 300, 340, 354] }: Props) {
  const gapAt = (column: number) => gaps.find((gap) => gap.column === column);
  return (
    <table className={css.table} style={{ width: widths.reduce((a, b) => a + b, 0) }}>
      <caption className="visually-hidden">{caption}</caption>
      <colgroup>{widths.map((w, i) => <col key={i} style={{ width: w }} />)}</colgroup>
      <thead>
        <tr>
          <th className="ui"><span className="visually-hidden">What</span></th>
          {columns.map((column, i) => (
            <th key={column.name} scope="col" className={i === 1 ? css.decided : undefined}>
              <Text look="ui-strong">{column.name}</Text>
              <Text look="small" tone="faded" className={css.under}>{column.under}</Text>
            </th>
          ))}
        </tr>
      </thead>
      <tbody>
        {rows.map((row, r) => (
          <tr key={row.name}>
            <th scope="row" className="ui">{row.name}</th>
            {columns.map((column, i) => {
              const gap = gapAt(i);
              if (gap) {
                if (r) return null;
                return (
                  <td key={column.name} rowSpan={rows.length} className={`${css.missing} ${css[gap.tone]} ${i === columns.length - 1 ? css.last : ""}`}>
                    <div className={css.why}>
                      <Text look="read-strong" tone={TITLE_TONE[gap.tone]}>{gap.title}</Text>
                      <Text>{gap.text}</Text>
                    </div>
                  </td>
                );
              }
              const cell = row.cells[i];
              return <td key={column.name} className={i === 1 ? css.decided : undefined}><Text as="span" look={LOOKS[i] ?? "read"} tone={cell?.tone}>{cell?.words}</Text></td>;
            })}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
