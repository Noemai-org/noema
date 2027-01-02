import type { ReactNode } from "react";

/** What a list shows when there is nothing in it: what will appear, what to do, and a drawing from public/art. The drawing is decoration, so it has no alt text. */
export function Empty({ title, text, act, art = "artwork/one-way-in.svg", as: Title = "h2" }: { title: string; text: string; act?: ReactNode; art?: string; /** h1 when it is all the page says. */ as?: "h1" | "h2" }) {
  return <div className="empty"><div><Title>{title}</Title><p>{text}</p>{act ? <div className="acts">{act}</div> : null}</div><img src={`/art/${art}`} alt="" /></div>;
}
