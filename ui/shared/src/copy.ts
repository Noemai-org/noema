// Layer 4 (design v3.3 section 11A): the copy mechanism. One copy file per surface; a screen refers to a key and never a string. Replacing a file replaces every word of its surface; a key that is missing is an error
// (E46), never an empty page. Words that the contract gives (reason labels, hold reasons, states, advice) are NOT here: they come from the backend's fixed labels, so a rewrite cannot change what a refusal means.
export const SURFACES = ["console", "person", "developer", "sandbox", "signin"] as const;
export type Surface = (typeof SURFACES)[number];
export type CopyFile = Readonly<Record<string, string>>;
export type CopyBundle = Readonly<Record<Surface, CopyFile>>;

export class MissingKey extends Error {
  constructor(surface: string, key: string) { super(`copy: surface "${surface}" has no key "${key}"`); }
}

export interface Copy { t(surface: Surface, key: string): string }

/** The lookup over one bundle. */
export function copyOf(bundle: CopyBundle): Copy {
  return { t(surface, key) { const v = bundle[surface]?.[key]; if (v === undefined) throw new MissingKey(surface, key); return v; } };
}
