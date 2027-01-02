import type { ReactNode } from "react";

const MARK = { yes: "", no: "no", open: "un", later: "td" } as const;
export type Check = { mark: keyof typeof MARK; title: string; text?: string; right?: ReactNode };

/** Things that were checked, each with a small mark and words that say the same. */
export function Checks({ items }: { items: Check[] }) {
  return <ul className="checks">{items.map((item) => <li key={item.title} className={MARK[item.mark]}><em /><span><b>{item.title}</b>{item.text ? <i>{item.text}</i> : null}</span>{item.right}</li>)}</ul>;
}
