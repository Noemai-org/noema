import type { ReactNode } from "react";
import { Text } from "./Text";

export type NoticeKind = "amber" | "red" | "green" | "neutral" | "rust";
type Props = { kind: NoticeKind; title: string; text?: string; acts?: ReactNode };

/** One thing the person has to know before the rest of the page. At most one on a screen. */
export function Notice({ kind, title, text, acts }: Props) {
  return (
    <section className={`notice notice-${kind}`} role={kind === "red" ? "alert" : "status"}>
      <div className="notice-words"><strong>{title}</strong>{text ? <Text tone="faded">{text}</Text> : null}</div>
      {acts ? <div className="acts">{acts}</div> : null}
    </section>
  );
}
