import { useId } from "react";
import type { Look } from "../styles/tokens";
import css from "./Field.module.css";
import { Icon, LineIcon } from "./Icon";
import { Text } from "./Text";

type Props = {
  label: string; name: string; value?: string; placeholder?: string; hint?: string; error?: string;
  width?: number; optional?: boolean;
  /** `select` in a layout file. */
  options?: string[];
  /** `h=` in a layout file: a box that takes several lines. */
  height?: number;
  look?: Look; type?: string;
};

export function Field({ label, name, value, placeholder, hint, error, width = 400, optional, options, height, look = "read", type = "text" }: Props) {
  const id = useId();
  const about = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined;
  const common = { id, name, defaultValue: value, "aria-describedby": about, "aria-invalid": error ? true : undefined, className: `${css.box} ${look} ${error ? css.bad : ""}` };
  return (
    <div className={css.field} style={{ width }}>
      <div className={css.top}>
        <label htmlFor={id} className="ui-strong">{label}</label>
        {optional ? <Text as="span" look="small" tone="stone">Optional</Text> : null}
      </div>
      {hint ? <div id={`${id}-hint`}><Text look="small" tone="faded">{hint}</Text></div> : null}
      <div className={css.wrap}>
        {options ? <><select {...common}>{options.map((o) => <option key={o}>{o}</option>)}</select><span className={css.down}><LineIcon name="down" stroke={1.5} /></span></>
          : height ? <textarea {...common} placeholder={placeholder} style={{ height }} />
          : <input {...common} type={type} placeholder={placeholder} />}
      </div>
      {error ? <div className={css.error} id={`${id}-error`}><Icon name="alert" size={16} tone="red" /><Text as="span" look="small-strong" tone="red">{error}</Text></div> : null}
    </div>
  );
}
