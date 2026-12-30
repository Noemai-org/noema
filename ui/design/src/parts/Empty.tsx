import type { ReactNode } from "react";
import { Art } from "./Art";
import css from "./Empty.module.css";
import { Text } from "./Text";

type Props = { title: string; text: string; act?: ReactNode; art: string; width?: number; /** `words-w=` in a layout file. */ wordsWidth?: number; artWidth?: number; artHeight?: number };

/** `<Empty>` in a layout file. What a list shows when there is nothing in it: words on the left, a drawing on the right. */
export function Empty({ title, text, act, art, width = 1144, wordsWidth = 460, artWidth = 470, artHeight = 300 }: Props) {
  return (
    <section className={css.panel} style={{ width }}>
      <div className={css.words}>
        <Text as="h2" look="heading" width={wordsWidth}>{title}</Text>
        <Text look="read" tone="faded" width={wordsWidth}>{text}</Text>
        {act ? <div className={css.act}>{act}</div> : null}
      </div>
      <Art file={art} width={artWidth} height={artHeight} />
    </section>
  );
}
