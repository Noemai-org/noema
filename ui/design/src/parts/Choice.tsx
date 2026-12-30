import type { ReactNode } from "react";
import css from "./Choice.module.css";
import { Text } from "./Text";

type Props = { title: string; text?: string; name: string; value: string; checked?: boolean; type?: "radio" | "checkbox"; width?: number; right?: ReactNode; onChange?: (value: string) => void };

/** One answer in a boxed list. The whole box is the press area. */
export function Choice({ title, text, name, value, checked, type = "radio", width = 400, right, onChange }: Props) {
  return (
    <label className={css.choice} style={{ width }}>
      <span className={css.sign}>
        <input type={type} name={name} value={value} defaultChecked={checked} onChange={() => onChange?.(value)} />
        {type === "checkbox" ? <svg viewBox="0 0 18 18" aria-hidden="true"><path d="M4.6 9.3L7.7 12.3L13.4 6" fill="none" stroke="var(--white)" strokeWidth={1.8} strokeLinecap="round" strokeLinejoin="round" /></svg> : null}
      </span>
      <span className={css.words}>
        <Text as="span" look={text ? "read-strong" : "read"}>{title}</Text>
        {text ? <Text as="span" tone="faded">{text}</Text> : null}
      </span>
      {right}
    </label>
  );
}

/** A small tick with words beside it, with no box around. */
export function Tick({ title, name, checked }: { title: string; name: string; checked?: boolean }) {
  return (
    <label className={css.tick}>
      <span className={css.sign}>
        <input type="checkbox" name={name} defaultChecked={checked} />
        <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 8.3L6.9 11L12 5.3" fill="none" stroke="var(--white)" strokeWidth={1.7} strokeLinecap="round" strokeLinejoin="round" /></svg>
      </span>
      <Text as="span">{title}</Text>
    </label>
  );
}
