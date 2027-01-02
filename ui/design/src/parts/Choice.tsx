type Props = { name: string; label: string; options: { value: string; title: string; text: string }[]; chosen?: string; onChange?: (value: string) => void };

/** Two or more answers, each in its own box. The whole box is the press area. */
export function Choice({ name, label, options, chosen, onChange }: Props) {
  return (
    <div className="choice" role="radiogroup" aria-label={label}>
      {options.map((option) => (
        <label key={option.value} className={option.value === chosen ? "on" : undefined}>
          <input type="radio" name={name} value={option.value} defaultChecked={option.value === chosen} onChange={() => onChange?.(option.value)} />
          <span><b>{option.title}</b><i>{option.text}</i></span>
        </label>
      ))}
    </div>
  );
}
