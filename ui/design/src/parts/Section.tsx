import type { ReactNode } from "react";

/** A titled part of a page. `right` is a link, a button or a few quiet words. */
export function Section({ title, text, right, children }: { title: string; text?: string; right?: ReactNode; children: ReactNode }) {
  return (
    <section className="sec">
      <div className="head2"><div><h2>{title}</h2>{text ? <p className="f">{text}</p> : null}</div>{right}</div>
      {children}
    </section>
  );
}

/** The page on the left, and what goes with it on the right. On a phone and a tablet the right side comes after. */
export function WithSide({ children, side }: { children: ReactNode; side: ReactNode }) {
  return <div className="withside"><div>{children}</div><aside className="rail">{side}</aside></div>;
}

/** A quiet panel. `dark` is for what only Decurrent can say: what was decided, proven, or told to the agent. */
export function Box({ title, dark, children }: { title: string; dark?: boolean; children: ReactNode }) {
  return <section className={dark ? "box k" : "box"}><h2>{title}</h2>{children}</section>;
}
