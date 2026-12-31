import type { ReactNode } from "react";
import { Text } from "./Text";

type Props = { title: string; text?: string; right?: ReactNode; gap?: number; children: ReactNode };

/** A titled part of a page. */
export function Section({ title, text, right, gap = 14, children }: Props) {
  return (
    <section className="col full" style={{ gap }}>
      <div className="sec-head">
        <div><h2 className="title">{title}</h2>{text ? <Text tone="faded">{text}</Text> : null}</div>
        {right}
      </div>
      {children}
    </section>
  );
}

/** Pieces side by side while each has `room` px, and one under the other when they don't. */
export function Columns({ children, room = 300, gap = 32 }: { children: ReactNode; room?: number; gap?: number }) {
  return <div className="flow" style={{ ["--room" as string]: `${room}px`, columnGap: gap }}>{children}</div>;
}
