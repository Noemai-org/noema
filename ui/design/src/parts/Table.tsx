import type { ReactNode } from "react";

export type Column = { /** Empty for a column with no name, such as the one with a link. */ name: string; /** Its share of the width. The numbers in one table are only compared with each other. */ width: number; align?: "right" };
/** A cell: nothing, words, or a strong line with a quieter one under it. */
export type Cell = ReactNode | { top: string; under?: string };
type Row = { key: string; cells: Cell[]; /** The row that waits for this person. */ hot?: boolean };

const isTwoLines = (cell: Cell): cell is { top: string; under?: string } => typeof cell === "object" && cell !== null && "top" in cell;

/** A table while there is room, and one block for each row on a phone, where each cell says which column it came from. */
export function Table({ columns, rows, foot }: { columns: Column[]; rows: Row[]; foot?: ReactNode }) {
  const all = columns.reduce((sum, column) => sum + column.width, 0);
  const side = (i: number) => (columns[i]?.align === "right" ? "r" : "");
  return (
    <>
      <table className="t">
        <colgroup>{columns.map((column, i) => <col key={i} style={{ width: `${((column.width / all) * 100).toFixed(2)}%` }} />)}</colgroup>
        <thead><tr>{columns.map((column, i) => (column.name ? <th key={i} scope="col" className={side(i)}>{column.name}</th> : <td key={i} />))}</tr></thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.key} className={row.hot ? "hot" : undefined}>
              {row.cells.map((cell, i) => <td key={i} className={cell === "" ? `${side(i)} nil`.trim() : side(i)} data-label={columns[i]?.name}><span className="cell">{isTwoLines(cell) ? <><b>{cell.top}</b>{cell.under ? <i>{cell.under}</i> : null}</> : cell}</span></td>)}
            </tr>
          ))}
        </tbody>
      </table>
      {foot ? <p className="foot">{foot}</p> : null}
    </>
  );
}
