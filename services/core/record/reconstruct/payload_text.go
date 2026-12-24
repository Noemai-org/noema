package reconstruct

import (
	"encoding/json"
	"strings"
	"unicode"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

// textRule is how a string member is checked when a pattern and the guard of a bare value are not enough (record-event.v4 minor 4.14, A1957; REQ-SEC-003, A154): RE2 has no lookahead, so a contract
// pattern written with one is checked by the rule it states, and a member the Record's guard judges by its path is judged by that path here too. payload_text_test.go maps each pattern to its rule.
type textRule int

const (
	textNone      textRule = iota
	textClaim              // the contract's ShownText: the guard's own rule for the text of an explanation claim, which admits a whole money string (A331)
	textDigits             // the outward digit pattern: no run of five or more digits, and none of ten or more when commas join them too
	textMasked             // the contract's masked reference: a masking mark, and four digits at most in the whole string
	textKeyID              // a key id, as the guard reads one: matched by its pattern first
	textSignature          // a signature value, as the guard reads one: matched by its pattern first
)

// maxCommaJoined is the count of digits joined by separators or commas that the outward pattern refuses (tools/contracts/digit_run.py, the second rule).
const maxCommaJoined = 10

func (sh shape) textFits(s string) bool {
	switch sh.text {
	case textClaim:
		return guardAdmits(map[string]any{"claims": []any{map[string]any{"text": s}}})
	case textDigits:
		return payloadguard.Mask(s) == s && payloadguard.CommaJoinedRun(s) < maxCommaJoined
	case textMasked:
		return strings.ContainsAny(s, "*\u2022\u2026") && digits(s) <= payloadguard.Limit
	case textKeyID:
		return sh.matches(s) && guardAdmits(map[string]any{"key_id": s})
	case textSignature:
		return sh.matches(s) && guardAdmits(map[string]any{"sig": map[string]any{"value": s}})
	}
	return false
}

func (sh shape) matches(s string) bool {
	for _, re := range sh.res {
		if re.MatchString(s) {
			return true
		}
	}
	return false
}

// guardAdmits reports whether the Record's guard admits the document, which places the value at the path the guard judges it by.
func guardAdmits(doc map[string]any) bool {
	raw, err := json.Marshal(doc)
	return err == nil && payloadguard.Check(raw) == nil
}

func digits(s string) int {
	n := 0
	for _, r := range s {
		if unicode.IsDigit(r) {
			n++
		}
	}
	return n
}
