import { SURFACES, type CopyBundle } from "./copy.js";

// The words check of E40, E41 and E42 over the copy files (design v3.3 11A): a rewrite of a copy file cannot bring back a banned word, a SYNTHETIC label, the old product name or five digits in a row.
const OLD_NAME = new RegExp("noe" + "ma", "iu");
const BANNED = /\b(?:tickets?|cases?|queues?|complaints?|investigations?|resolutions?|unresolved|customers?|candidates?)\b|\btake it\b/iu;
const SYNTHETIC = /synthetic|made[- ]up/iu;
const DIGIT_RUN = /\p{Nd}(?:[\s\u00a0.\-/_:]*\p{Nd}){4}/u;
const CLOCK = /\b\d{1,2}:\d{2}(?::\d{2})?\b|\b\d{4}-\d{2}-\d{2}\b/gu;

export interface Finding { surface: string; key: string; rule: "E40" | "E41" | "E42" | "brand"; text: string }

export function checkWords(bundle: CopyBundle): Finding[] {
  const out: Finding[] = [];
  for (const surface of SURFACES) for (const [key, text] of Object.entries(bundle[surface] ?? {})) {
    const add = (rule: Finding["rule"]) => out.push({ surface, key, rule, text: text.slice(0, 80) });
    if (SYNTHETIC.test(text)) add("E40");
    if (BANNED.test(text)) add("E41");
    if (OLD_NAME.test(text) || OLD_NAME.test(key)) add("brand");
    if (DIGIT_RUN.test(text.replace(CLOCK, " "))) add("E42");
  }
  return out;
}
