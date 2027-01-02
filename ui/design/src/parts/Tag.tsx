/** The colour says how something stands: green is proven or allowed, amber is not known yet, red is refused or didn’t happen, rust waits for a person. Plain is everything else. */
export type Tone = "plain" | "green" | "amber" | "red" | "rust";
export const TONE: Record<Tone, string> = { plain: "", green: "g", amber: "a", red: "x", rust: "c" };
export const classes = (...names: (string | false | undefined)[]) => names.filter(Boolean).join(" ");

/** A short label. Its words always say what its colour says. */
export function Tag({ children, tone = "plain" }: { children: string; tone?: Tone }) {
  return <span className={classes("tag", TONE[tone])}>{children}</span>;
}
