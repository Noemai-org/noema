import type { ReactNode } from "react";
import { Link } from "react-router";
import { Text } from "./Text";

type Column = { name: string; /** The share of the width it gets. The numbers in one table are only compared with each other. */ width: number; align?: "left" | "right" | "center" };
type Row = { key: string; cells: ReactNode[]; /** The whole row goes here. The first cell of plain words carries the link. */ to?: string; label?: string; chosen?: boolean };
type Props = { columns: Column[]; rows: Row[]; pad?: number; caption: string; header?: boolean };

/** A table while there is room for it, and one card for each row when there isn't. Each cell then says which column it came from. */
export function Table({ columns, rows, pad = 11, caption, header = true }: Props) {
  const side = (align?: Column["align"]) => (align === "right" ? "ar" : align === "center" ? "ac" : undefined);
  const all = columns.reduce((sum, c) => sum + c.width, 0);
  return (
    <div className="tbl-box">
      <table className={`tbl tk${all > 900 ? 760 : all > 560 ? 560 : 420}`} style={{ ["--tp" as string]: `${pad}px` }}>
        <caption className="visually-hidden">{caption}</caption>
        <colgroup>{columns.map((c, i) => <col key={i} style={{ width: `${((c.width / all) * 100).toFixed(1)}%` }} />)}</colgroup>
        <thead className={header ? undefined : "visually-hidden"}>
          <tr>{columns.map((c, i) => <th key={i} scope="col" className={side(c.align)}>{c.name || <span className="visually-hidden">Open</span>}</th>)}</tr>
        </thead>
        <tbody>
          {rows.map((row) => (
            <tr key={row.key} className={[row.to ? "open" : "", row.chosen ? "sel" : ""].filter(Boolean).join(" ") || undefined}>
              {row.cells.map((cell, i) => (
                <td key={i} className={side(columns[i]?.align)} data-label={i ? columns[i]?.name || undefined : undefined}>
                  {i === 0 && row.to ? <Link className="cover" to={row.to} aria-label={row.label}>{cell}</Link> : cell}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

/** A strong line with a small grey one under it: the usual first cell. */
export function TwoLines({ top, under }: { top: string; under: string }) {
  return <span className="col g1"><Text as="span" look="ui-strong">{top}</Text><Text as="span" look="small" tone="faded">{under}</Text></span>;
}
