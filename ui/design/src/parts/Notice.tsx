import type { ReactNode } from "react";
import css from "./Notice.module.css";
import { Text } from "./Text";

export type NoticeKind = "amber" | "red" | "green" | "neutral" | "rust";
type Props = { kind: NoticeKind; title: string; text?: string; acts?: ReactNode; width?: number };

/** One thing the person has to know before the rest of the page. At most one on a screen. */
export function Notice({ kind, title, text, acts, width }: Props) {
  return (
    <section className={`${css.notice} ${css[kind]}`} style={{ width }} role={kind === "red" ? "alert" : "status"}>
      <div className={css.words}>
        <Text look="ui-strong">{title}</Text>
        {text ? <Text tone="faded">{text}</Text> : null}
      </div>
      {acts ? <div className={css.acts}>{acts}</div> : null}
    </section>
  );
}
