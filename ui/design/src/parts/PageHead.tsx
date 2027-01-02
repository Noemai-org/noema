import type { ReactNode } from "react";
import { TextLink } from "./TextLink";

type Props = {
  title: string;
  text?: string;
  /** The page this one came from, and the reference of what is open. */
  back?: { name: string; to: string; reference?: string };
  tags?: ReactNode;
  acts?: ReactNode;
};

export function PageHead({ title, text, back, tags, acts }: Props) {
  return (
    <>
      {back ? <p className="crumb"><TextLink to={back.to}>{back.name}</TextLink>{back.reference ? <span className="m">{back.reference}</span> : null}</p> : null}
      <div className="head">
        <div>
          <h1>{title}</h1>
          {text ? <p className="sub2">{text}</p> : null}
          {tags ? <div className="tags">{tags}</div> : null}
        </div>
        {acts ? <div className="acts">{acts}</div> : null}
      </div>
    </>
  );
}
