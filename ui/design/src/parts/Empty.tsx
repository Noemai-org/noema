import type { ReactNode } from "react";
import { Art } from "./Art";
import { Text } from "./Text";

type Props = { title: string; text: string; act?: ReactNode; art: string };

/** What a list shows when there is nothing in it: words on the left, a drawing on the right. On a phone the drawing goes on top. */
export function Empty({ title, text, act, art }: Props) {
  return (
    <section className="empty">
      <div className="empty-words">
        <Text as="h2" look="heading">{title}</Text>
        <Text look="read" tone="faded">{text}</Text>
        {act}
      </div>
      <Art file={art} />
    </section>
  );
}
