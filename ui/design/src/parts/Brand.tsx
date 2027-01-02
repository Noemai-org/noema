import { Link } from "react-router";
import { Logo } from "./Icon";

/** The logo, and the name of the surface beside it. It is in every page frame, so no screen leaves it out or adds another. */
export function Brand({ surface, to, again }: { surface: string; to: string; /** The second copy in a frame, which shows at another width. */ again?: boolean }) {
  return (
    <span className="bl" data-again={again || undefined}>
      <Link className="brand" to={to}><Logo width={118} /></Link>
      <span className="sf">{surface}</span>
    </span>
  );
}
