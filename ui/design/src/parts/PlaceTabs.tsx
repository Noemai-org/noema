import { Link } from "react-router";

type Props = { items: readonly { name: string; to: string; count?: number }[]; on: string; label: string };

/** The pages of one place, under the top bar. They are links, so the address changes. On a phone the row slides sideways by itself. */
export function PlaceTabs({ items, on, label }: Props) {
  return (
    <nav className="sub" aria-label={label}>
      {items.map((tab) => <Link key={tab.name} to={tab.to} aria-current={tab.name === on ? "page" : undefined}>{tab.name}{tab.count ? <em>{tab.count}</em> : null}</Link>)}
    </nav>
  );
}

/** One list, seen in different ways, with how many are in each. */
export function Chips({ items, on }: Pick<Props, "items" | "on">) {
  return (
    <div className="chips">
      {items.map((chip) => <Link key={chip.name} to={chip.to} aria-current={chip.name === on ? "true" : undefined}>{chip.name}{chip.count ? <> <em>{chip.count.toLocaleString("en")}</em></> : null}</Link>)}
    </div>
  );
}
