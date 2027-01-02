import type { ReactNode } from "react";
import { Link } from "react-router";

/** A link inside words, or a small action beside them. Always underlined. */
export function TextLink({ children, to, onClick }: { children: ReactNode; to?: string; onClick?: () => void }) {
  if (to) return <Link className="u" to={to}>{children}</Link>;
  return <button type="button" className="u" onClick={onClick}>{children}</button>;
}
