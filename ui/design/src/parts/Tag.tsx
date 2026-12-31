import css from "./Tag.module.css";

export type TagKind = "neutral" | "green" | "amber" | "red" | "outline" | "rust" | "dark";

export function Tag({ children, kind = "neutral", mono }: { children: string; kind?: TagKind; mono?: boolean }) {
  return <span className={`${css.tag} ${css[kind]} ${mono ? "mono-small" : "small-strong"}`}>{children}</span>;
}

/** How far an agent may go. Always in capitals, always one of these five. */
export type ModeName = "OFF" | "READ" | "SHADOW" | "ASSISTED" | "GOVERNED";
const MODE_KIND: Record<ModeName, TagKind> = { OFF: "neutral", READ: "neutral", SHADOW: "neutral", ASSISTED: "outline", GOVERNED: "rust" };

export function Mode({ mode }: { mode: ModeName }) {
  return <Tag kind={MODE_KIND[mode]} mono>{mode}</Tag>;
}

/** What was decided. Always in capitals, always one of these four, and always from the backend. */
export type OutcomeName = "EXECUTE" | "REFUSE" | "HOLD" | "HANDOFF";

export function Outcome({ outcome }: { outcome: OutcomeName }) {
  return <Tag kind="dark" mono>{outcome}</Tag>;
}
