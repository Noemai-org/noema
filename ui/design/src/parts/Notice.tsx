import type { ReactNode } from "react";
import { classes, TONE, type Tone } from "./Tag";

/** One thing the person has to know before the rest of the page. At most one on a screen. */
export function Notice({ tone = "plain", title, text, act }: { tone?: Tone; title: string; text?: string; act?: ReactNode }) {
  return <div className={classes("note", TONE[tone])} role={tone === "red" ? "alert" : "status"}><div><b>{title}</b>{text ? <p>{text}</p> : null}</div>{act}</div>;
}
