package packdoc

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode/utf8"
)

// The bounds of control_refs, as contracts/schemas/policy-rule.v2.json states them (ruled by A896: bounds on a tag, not safety thresholds). A test holds them to that file.
const (
	maxControlRefs     = 16
	maxControlRefChars = 120
)

// CheckControlRefs holds a rule's control_refs to the contract (PCK-06, REQ-AUD-003). The member is optional. A reference is an opaque tag, never a compliance claim, so it is checked for form only.
// Both readers of a policy rule use this one check: the view (viewPolicy) and the policy loader (trust/policy), which reads the rules from the pack's own bytes.
func CheckControlRefs(raw json.RawMessage) error {
	if raw == nil {
		return nil
	}
	var refs []*string
	if err := json.Unmarshal(raw, &refs); err != nil {
		return errors.New("control_refs is not a list of strings")
	}
	if len(refs) == 0 || len(refs) > maxControlRefs {
		return errors.New("control_refs is empty, null or longer than the contract allows")
	}
	seen := make(map[string]bool, len(refs))
	for _, r := range refs {
		if r == nil || *r == "" || utf8.RuneCountInString(*r) > maxControlRefChars || strings.ContainsAny(*r, "\r\n") {
			return errors.New("a control reference is not one non-empty line within the contract's length")
		}
		if seen[*r] {
			return errors.New("control_refs names one reference twice")
		}
		seen[*r] = true
	}
	return nil
}
