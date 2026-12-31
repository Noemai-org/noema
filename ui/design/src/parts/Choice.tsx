import type { ReactNode } from "react";
import { Text } from "./Text";

type Props = { title: string; text?: string; name: string; value: string; checked?: boolean; type?: "radio" | "checkbox"; right?: ReactNode; onChange?: (value: string) => void };

/** One answer in a boxed list. The whole box is the press area. */
export function Choice({ title, text, name, value, checked, type = "radio", right, onChange }: Props) {
  return (
    <label className="choice">
      <input className={`box ${type === "radio" ? "box-round" : ""}`} type={type} name={name} value={value} defaultChecked={checked} onChange={() => onChange?.(value)} />
      <span className="choice-words">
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
    <label className="tick">
      <input className="box" type="checkbox" name={name} defaultChecked={checked} />
      <Text as="span">{title}</Text>
    </label>
  );
}
