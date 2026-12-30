import { Fragment, type ReactNode } from "react";
import { Link } from "react-router";
import css from "./PageHead.module.css";
import { Text } from "./Text";

type Props = { title: string; text?: string; crumbs?: { name: string; to?: string }[]; beside?: ReactNode; acts?: ReactNode };

export function PageHead({ title, text, crumbs, beside, acts }: Props) {
  return (
    <header className={css.head}>
      <div className={css.words}>
        {crumbs ? (
          <nav className={css.crumbs} aria-label="Where you are">
            {crumbs.map((crumb, i) => (
              <Fragment key={crumb.name}>
                {i ? <Text as="span" look="small" tone="stone">/</Text> : null}
                <Text as="span" look="small" tone="faded">{crumb.to ? <Link to={crumb.to}>{crumb.name}</Link> : crumb.name}</Text>
              </Fragment>
            ))}
          </nav>
        ) : null}
        <div className={css.title}><Text as="h1" look="heading">{title}</Text>{beside}</div>
        {text ? <Text tone="faded">{text}</Text> : null}
      </div>
      {acts ? <div className={css.acts}>{acts}</div> : null}
    </header>
  );
}
