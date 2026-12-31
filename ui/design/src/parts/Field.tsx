import { useId } from "react";
import { Icon } from "./Icon";
import { Text } from "./Text";

type Props = {
  label: string; name: string; value?: string; placeholder?: string; hint?: string; error?: string; optional?: boolean;
  /** Gives a list to pick from. */
  options?: string[];
  /** A box that takes several lines, this many px high. */
  height?: number;
  type?: string;
};

export function Field({ label, name, value, placeholder, hint, error, optional, options, height, type = "text" }: Props) {
  const id = useId();
  const about = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined;
  const common = { id, name, defaultValue: value, "aria-describedby": about, "aria-invalid": error ? true : undefined, className: `input ${error ? "bad" : ""}` };
  return (
    <div className="field">
      <div className="row g8 ac_">
        <label htmlFor={id} className="ui-strong">{label}</label>
        {optional ? <Text as="span" look="small" tone="stone">Optional</Text> : null}
      </div>
      {hint ? <div id={`${id}-hint`}><Text look="small" tone="faded">{hint}</Text></div> : null}
      {options ? <select {...common}>{options.map((o) => <option key={o}>{o}</option>)}</select>
        : height ? <textarea {...common} placeholder={placeholder} style={{ height }} />
        : <input {...common} type={type} placeholder={placeholder} />}
      {error ? <div className="field-error" id={`${id}-error`}><Icon name="alert" size={16} tone="red" /><Text as="span" look="small-strong" tone="red">{error}</Text></div> : null}
    </div>
  );
}
