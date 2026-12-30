import { Link } from "react-router";
import css from "./Tabs.module.css";

export function Tabs({ items, on, label, width }: { items: { name: string; to: string }[]; on: string; label: string; width?: number }) {
  return (
    <nav className={css.tabs} aria-label={label} style={{ width }}>
      {items.map((tab) => (
        <Link key={tab.name} to={tab.to} className={`${css.tab} ${tab.name === on ? `${css.on} ui-strong` : "ui"}`} aria-current={tab.name === on ? "page" : undefined}>{tab.name}</Link>
      ))}
    </nav>
  );
}
