import { SURFACES, type CopyBundle } from "./copy.js";

// The words check of E40, E41 and E42 over the copy files (design v3.3 11A): a rewrite of a copy file cannot bring back a banned word, a SYNTHETIC label, the old product name or five digits in a row.
const OLD_NAME = new RegExp("noe" + "ma", "iu");
const BANNED = /\b(?:tickets?|cases?|queues?|complaints?|investigations?|resolutions?|unresolved|customers?|candidates?)\b|\btake it\b/iu;
const SYNTHETIC = /synthetic|made[- ]up/iu;

// The digit-run rule, equal to the shared one (tools/contracts/digit_run.py, the Record guard's `separators`, and ui/src/privacy.ts): five digits of any script joined by any number of separators are a run, except a
// whole money string rendered from integer minor units. contracts/fixtures/digit_run_vectors.json holds the shared vectors; the shared-layer test gives each its verdict through `hasDigitRun`.
const SEPARATORS = String.raw`\t\n\f\r \x0b\x1c-\x1f\x85\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\u2212\u00b7\u30fb\uff0e\uff0f\uff1a\uff3f`;
const FIVE_DIGITS = new RegExp(String.raw`\p{Nd}(?:[${SEPARATORS}]*\p{Nd}){4}`, "u");
const MONEY = /^[A-Z]{3} [0-9]{1,3}(?:,[0-9]{3})*(?:\.[0-9]{2})?$/;
const whole = (t: string): boolean => MONEY.test(t) && (t.slice(4).split(".")[0] ?? "").replace(/,/g, "").length <= 9;
export const hasDigitRun = (text: string): boolean => FIVE_DIGITS.test(text) && !whole(text);

export interface Finding { surface: string; key: string; rule: "E40" | "E41" | "E42" | "brand"; text: string }

export function checkWords(bundle: CopyBundle): Finding[] {
  const out: Finding[] = [];
  for (const surface of SURFACES) for (const [key, text] of Object.entries(bundle[surface] ?? {})) {
    const add = (rule: Finding["rule"]) => out.push({ surface, key, rule, text: text.slice(0, 80) });
    if (SYNTHETIC.test(text)) add("E40");
    if (BANNED.test(text)) add("E41");
    if (OLD_NAME.test(text) || OLD_NAME.test(key)) add("brand");
    if (hasDigitRun(text)) add("E42");
  }
  return out;
}
