import type { ReactNode } from "react";
import { Link } from "react-router";
import { Icon } from "./Icon";
import type { IconName } from "./icon-paths";
import type { Color } from "../styles/tokens";

export type ButtonKind = "primary" | "secondary" | "danger" | "danger-line" | "quiet" | "white" | "dark" | "rust";

type Props = {
  children: ReactNode;
  kind?: ButtonKind;
  big?: boolean;
  /** As wide as the room it has. */
  full?: boolean;
  icon?: IconName;
  /** Goes to another page. Leave it out for something that acts. */
  to?: string;
  onClick?: () => void;
  disabled?: boolean;
  type?: "button" | "submit";
};

const ICON_TONE: Record<ButtonKind, Color> = { primary: "white", secondary: "ink", danger: "white", "danger-line": "red", quiet: "ink", white: "ink", dark: "white", rust: "white" };

export function Button({ children, kind = "secondary", big, full, icon, to, onClick, disabled, type = "button" }: Props) {
  const className = ["btn", `btn-${disabled ? "off" : kind}`, big ? "btn-big" : "", full ? "btn-full" : ""].filter(Boolean).join(" ");
  const inside = <>{icon ? <Icon name={icon} tone={disabled ? "stone" : ICON_TONE[kind]} /> : null}{children}</>;
  if (to && !disabled) return <Link className={className} to={to}>{inside}</Link>;
  return <button className={className} type={type} onClick={onClick} disabled={disabled}>{inside}</button>;
}

/** Buttons beside each other. `reach` keeps them at the bottom of a phone, where a thumb is. Use it for the one decision of a page. */
export function Actions({ children, reach }: { children: ReactNode; reach?: boolean }) {
  return <div className={reach ? "acts bottom" : "acts"}>{children}</div>;
}
