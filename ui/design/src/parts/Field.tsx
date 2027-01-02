import { useId } from "react";

type Props = { label: string; name: string; value?: string; hint?: string; error?: string; /** Several lines, and at most 500 characters, as every reason has. */ long?: boolean; type?: string };

export function Field({ label, name, value, hint, error, long, type = "text" }: Props) {
  const id = useId();
  const about = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""].filter(Boolean).join(" ") || undefined;
  const common = { name, defaultValue: value, "aria-describedby": about, "aria-invalid": error ? true : undefined };
  return (
    <div className="field">
      <label><span>{label}</span>{long ? <textarea {...common} rows={3} maxLength={500} /> : <input {...common} type={type} />}</label>
      {hint ? <p className="f" id={`${id}-hint`}>{hint}</p> : null}
      {error ? <p className="bad" id={`${id}-error`}>{error}</p> : null}
    </div>
  );
}
