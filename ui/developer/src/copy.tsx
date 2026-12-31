import { createContext, useContext, type ReactNode } from "react";

// Layer 4 (design v3.2 section 11A): every word on a screen is a key in one copy file. A screen refers to a key, never to a string.
// A missing key throws, so a rewrite that drops a key fails the build instead of showing a blank.
export type CopyValue = string | readonly string[];
export type Copy = Readonly<Record<string, CopyValue>>;

export const CopyContext = createContext<Copy | null>(null);

export function useCopy(): Copy {
  const c = useContext(CopyContext);
  if (!c) throw new Error("no copy file provided");
  return c;
}
export function lookup(copy: Copy, key: string): CopyValue {
  const v = copy[key];
  if (v === undefined) throw new Error(`missing copy key: ${key}`);
  return v;
}
export function str(copy: Copy, key: string): string {
  const v = lookup(copy, key);
  return typeof v === "string" ? v : v.join(" ");
}
export function has(copy: Copy, key: string): boolean {
  return copy[key] !== undefined;
}
/** One string from the copy file. */
export function T({ k }: { k: string }): ReactNode {
  return str(useCopy(), k);
}
/** Paragraphs from the copy file: a string is one paragraph, an array is one each. */
export function Paras({ k }: { k: string }) {
  const v = lookup(useCopy(), k);
  const list = typeof v === "string" ? [v] : v;
  return <>{list.map((p, i) => <p key={i}>{p}</p>)}</>;
}
export function useStr(k: string): string {
  return str(useCopy(), k);
}
