// The shared digit-run rule (ui/src/privacy.ts, the Record guard's `separators`, contracts/fixtures/digit_run_vectors.json): five digits of any script joined by any number of separators, so a grouped
// card number is a run (AGENT-13). The one copy of it in the console, which is built from its own source root; test/console-session.test.mjs holds it to the shared vectors.
const SEPARATORS = String.raw`\t\n\f\r \x0b\x1c-\x1f\x85\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\u2212\u00b7\u30fb\uff0e\uff0f\uff1a\uff3f`;
const DIGIT_RUN = new RegExp(String.raw`\p{Nd}(?:[${SEPARATORS}]*\p{Nd}){4}`, "u");

/** True when the text holds a run of five digits, however they are grouped. */
export function hasDigitRun(text: string): boolean {
  return DIGIT_RUN.test(text);
}
