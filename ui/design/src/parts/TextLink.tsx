import type { ReactNode } from "react";
import { Link } from "react-router";
import { color, type Color, type Look } from "../styles/tokens";
import css from "./TextLink.module.css";

type Props = { children: ReactNode; to?: string; onClick?: () => void; look?: Look; tone?: Color };

export function TextLink({ children, to, onClick, look = "ui-strong", tone = "ink" }: Props) {
  if (to) return <Link className={`${css.link} ${look}`} style={{ color: color(tone) }} to={to}>{children}</Link>;
  return <button type="button" className={`${css.link} ${css.act} ${look}`} style={{ color: color(tone) }} onClick={onClick}>{children}</button>;
}
