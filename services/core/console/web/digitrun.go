package web

import "regexp"

// The shared digit-run rule (ui/console/src/digitrun.ts, ui/src/privacy.ts, the Record guard's `separators`, contracts/fixtures/digit_run_vectors.json): five digits of any script joined by any number
// of separators are a run, so a grouped card number is a run (AGENT-13). This package may not link the Record (the console boundary test), so the rule is restated here and held to the shared vectors by
// label_internal_test.go. A digit is a Unicode Nd character.
const digitRunSeparators = `\t\n\f\r \x0b\x1c-\x1f\x{85}\p{Z}\p{Cf}\p{M}\p{Pd}\p{Ps}\p{Pe}.\-/_:\x{2212}\x{b7}\x{30fb}\x{ff0e}\x{ff0f}\x{ff1a}\x{ff3f}`

var digitRun = regexp.MustCompile(`\p{Nd}(?:[` + digitRunSeparators + `]*\p{Nd}){4}`)
