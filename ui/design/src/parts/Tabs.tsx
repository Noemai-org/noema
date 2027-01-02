import { Link } from "react-router";

/** On a phone the row slides sideways by itself. The page never does. */
export function Tabs({ items, on, label }: { items: { name: string; to: string }[]; on: string; label: string }) {
  return (
    <nav className="tabs" aria-label={label}>
      {items.map((tab) => <Link key={tab.name} to={tab.to} aria-current={tab.name === on ? "page" : undefined}>{tab.name}</Link>)}
    </nav>
  );
}
