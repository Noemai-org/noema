import { Fragment, type ReactNode } from "react";
import { Link } from "react-router";
import { Text } from "./Text";

type Props = { title: string; text?: string; crumbs?: { name: string; to?: string }[]; beside?: ReactNode; acts?: ReactNode };

export function PageHead({ title, text, crumbs, beside, acts }: Props) {
  return (
    <header className="head">
      <div className="head-words">
        {crumbs ? (
          <nav className="crumbs small" aria-label="Where you are">
            {crumbs.map((crumb, i) => (
              <Fragment key={crumb.name}>
                {i ? <span aria-hidden="true">/</span> : null}
                {crumb.to ? <Link to={crumb.to}>{crumb.name}</Link> : <span>{crumb.name}</span>}
              </Fragment>
            ))}
          </nav>
        ) : null}
        <div className="head-title"><h1 className="heading">{title}</h1>{beside}</div>
        {text ? <Text tone="faded">{text}</Text> : null}
      </div>
      {acts ? <div className="acts">{acts}</div> : null}
    </header>
  );
}
