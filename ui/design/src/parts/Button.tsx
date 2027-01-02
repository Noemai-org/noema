import type { ReactNode } from "react";
import { Link } from "react-router";
import { classes } from "./Tag";

/** solid: the one main action. line: everything else. stop: stopping, and nothing else. */
export type ButtonKind = "solid" | "line" | "stop";
const LOOK: Record<ButtonKind, string> = { solid: "btn", line: "btn line", stop: "btn red" };

type Props = {
  children: ReactNode;
  kind?: ButtonKind;
  big?: boolean;
  /** The button in the top bar that stops everything, or lifts the stop. It is in view at every width. */
  stop?: boolean;
  /** Goes to another page. Leave it out for something that acts. */
  to?: string;
  onClick?: () => void;
  type?: "button" | "submit";
};

/** 44px high on a phone and a tablet, by itself. */
export function Button({ children, kind = "solid", big, stop, to, onClick, type = "button" }: Props) {
  const look = classes(LOOK[kind], big && "big", stop && "stop");
  if (to) return <Link className={look} to={to}>{children}</Link>;
  return <button className={look} type={type} onClick={onClick}>{children}</button>;
}

/** Buttons beside each other. `reach` keeps them at the bottom of a phone, where a thumb is. Use it for the one decision of a page. */
export function Actions({ children, reach }: { children: ReactNode; reach?: boolean }) {
  return <div className={reach ? "acts bottom" : "acts"}>{children}</div>;
}
