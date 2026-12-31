import { Link } from "react-router";
import { Logo } from "./Icon";

/** The logo, the name, and the name of the surface beside it. It is in every page frame, so no screen leaves it out or adds a second one. */
export function Brand({ surface, to, height = 19 }: { surface: string; to: string; height?: number }) {
  return (
    <span className="brandline">
      <Link className="brand" to={to} aria-label="Decurrent, home"><Logo height={height} /></Link>
      <span className="surface">{surface}</span>
    </span>
  );
}
