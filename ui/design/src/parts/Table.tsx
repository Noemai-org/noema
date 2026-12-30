import type { ReactNode } from "react";
import { Link } from "react-router";
import css from "./Table.module.css";
import { Text } from "./Text";

type Column = { name: string; width: number; align?: "left" | "right" | "center" };
type Row = { key: string; cells: ReactNode[]; /** The whole row goes here. The first cell of plain words carries the link. */ to?: string; label?: string; chosen?: boolean };
type Props = { columns: Column[]; rows: Row[]; pad?: number; caption: string; header?: boolean };

/** `<Table>` in a layout file. Column widths and row padding are in the first line there. */
export function Table({ columns, rows, pad = 11, caption, header = true }: Props) {
  const side = (align?: Column["align"]) => (align === "right" ? css.right : align === "center" ? css.centre : "");
  return (
    <table className={css.table} style={{ width: columns.reduce((sum, c) => sum + c.width, 0), ["--pad" as string]: `${pad}px` }}>
      <caption className="visually-hidden">{caption}</caption>
      <colgroup>{columns.map((c, i) => <col key={i} style={{ width: c.width }} />)}</colgroup>
      <thead className={header ? undefined : "visually-hidden"}>
        <tr>{columns.map((c, i) => <th key={i} scope="col" className={`small ${side(c.align)}`}>{c.name || <span className="visually-hidden">Open</span>}</th>)}</tr>
      </thead>
      <tbody>
        {rows.map((row) => (
          <tr key={row.key} className={[css.row, row.to ? css.goes : "", row.chosen ? css.chosen : ""].join(" ")}>
            {row.cells.map((cell, i) => (
              <td key={i} className={`${css.cell} ui ${side(columns[i]?.align)}`}>
                {i === 0 && row.to ? <Link className={css.cover} to={row.to} aria-label={row.label}>{cell}</Link> : cell}
              </td>
            ))}
          </tr>
        ))}
      </tbody>
    </table>
  );
}

/** A strong line with a small grey one under it: the usual first cell. */
export function TwoLines({ top, under }: { top: string; under: string }) {
  return <span className={css.two}><Text as="span" look="ui-strong">{top}</Text><Text as="span" look="small" tone="faded">{under}</Text></span>;
}
