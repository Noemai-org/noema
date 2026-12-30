import type { ReactNode } from "react";
import { Link } from "react-router";
import css from "./Button.module.css";
import { Icon } from "./Icon";
import type { IconName } from "./icon-paths";
import type { Color } from "../styles/tokens";

export type ButtonKind = "primary" | "secondary" | "danger" | "danger-line" | "quiet" | "white" | "dark" | "rust";

type Props = {
  children: ReactNode;
  kind?: ButtonKind;
  big?: boolean;
  icon?: IconName;
  width?: number;
  /** Goes to another page. Leave it out for something that acts. */
  to?: string;
  onClick?: () => void;
  /** `kind=off` in a layout file. */
  disabled?: boolean;
  type?: "button" | "submit";
};

const ICON_TONE: Record<ButtonKind, Color> = { primary: "white", secondary: "ink", danger: "white", "danger-line": "red", quiet: "ink", white: "ink", dark: "white", rust: "white" };

export function Button({ children, kind = "secondary", big, icon, width, to, onClick, disabled, type = "button" }: Props) {
  const className = [css.button, css[kind], big ? css.big : "", icon ? css.withIcon : "", big ? "web-button" : "ui-strong"].filter(Boolean).join(" ");
  const inside = <>{icon ? <Icon name={icon} tone={disabled ? "stone" : ICON_TONE[kind]} /> : null}{children}</>;
  if (to && !disabled) return <Link className={className} style={{ width }} to={to}>{inside}</Link>;
  return <button className={className} style={{ width }} type={type} onClick={onClick} disabled={disabled}>{inside}</button>;
}
