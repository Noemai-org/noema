import copy from "../design/copy/console.json";

type Copy = typeof copy;
type Key = { [S in keyof Copy & string]: `${S}.${keyof Copy[S] & string}` }[keyof Copy & string];

/** One sentence of the console, by its key in design/copy/console.json. A component never holds a sentence, so new words replace one file. `{name}` in a sentence is filled from `values`. */
export function say(key: Key, values: Record<string, string> = {}): string {
  const at = key.indexOf(".");
  const words = (copy as Record<string, Record<string, string>>)[key.slice(0, at)]?.[key.slice(at + 1)];
  if (words === undefined) throw new Error(`design/copy/console.json has no ${key}`);
  return words.replace(/\{(\w+)\}/g, (whole, name: string) => values[name] ?? whole);
}
