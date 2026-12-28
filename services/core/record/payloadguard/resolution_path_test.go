package payloadguard_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

const resolvedType = "CANDIDATES_RESOLVED"

// A2159, A193 (OD-P-314; REQ-AUD-003, REQ-AMB-002): the record of a resolution names the reference the target minted at the three places the ranker writes it. A bare number passes there as it does at
// the two paths of A193 (DEBT-30), and nowhere else.
func TestAResolutionNamesATargetsReferenceAtItsOwnPaths(t *testing.T) {
	for name, js := range map[string]string{
		"the resolved target":       `{"resolved_target":"test.transaction:TX88213"}`,
		"the resolved candidate":    `{"resolved_candidate_id":"TX88213"}`,
		"a candidate":               `{"candidates":[{"candidate_id":"TX88212"},{"candidate_id":"test.transaction:TX88213"}]}`,
		"ten digits":                `{"resolved_target":"test.transaction:TX0000123456"}`,
		"a bare number, as in A193": `{"resolved_target":"4111111111111111"}`,
		"a token of 64 characters":  `{"resolved_target":"` + strings.Repeat("a", 59) + `12345"}`,
	} {
		if err := payloadguard.CheckEvent(resolvedType, []byte(js)); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
		if got := payloadguard.ScanEvent(resolvedType, "cns_synth0001", []byte(js)); len(got) != 0 {
			t.Errorf("%s: the scan of the Record finds %v", name, got)
		}
		for _, other := range []string{"", "DECISION_MADE", "CLARIFICATION_REQUESTED", "candidates_resolved", resolvedType + " "} {
			if err := payloadguard.CheckEvent(other, []byte(js)); !errors.Is(err, payloadguard.ErrDigitRun) {
				t.Errorf("%s in an event of type %q: err %v, want ErrDigitRun", name, other, err)
			}
		}
		if err := payloadguard.Check([]byte(js)); !errors.Is(err, payloadguard.ErrDigitRun) {
			t.Errorf("%s with no event type: err %v, want ErrDigitRun", name, err)
		}
	}
}

// A2159 (INV-25, AGENT-13): the rest of the event, and every other shape at the three paths, is refused as before.
func TestAResolutionIsHeldToTheDigitRuleEverywhereElse(t *testing.T) {
	for name, js := range map[string]string{
		"a space":                       `{"resolved_target":"4111 1111 1111 1111"}`,
		"a space at the end":            `{"resolved_candidate_id":"TX88213 "}`,
		"a new line at the end":         `{"resolved_candidate_id":"TX88213\n"}`,
		"65 characters":                 `{"resolved_target":"` + strings.Repeat("a", 60) + `12345"}`,
		"digits of another script":      `{"resolved_target":"TX٨٨٢١٣"}`,
		"a candidate with a space":      `{"candidates":[{"candidate_id":"TX 88213"}]}`,
		"a reason":                      `{"why_not":["TX88213"]}`,
		"the state":                     `{"state":"TX88213"}`,
		"another member of a candidate": `{"candidates":[{"label":"TX88213"}]}`,
		"a member below a candidate":    `{"candidates":[{"features":{"candidate_id":"TX88213"}}]}`,
		"a member below the target":     `{"resolved_target":{"id":"TX88213"}}`,
		"a list as the target":          `{"resolved_target":["TX88213"]}`,
		"the target, nested":            `{"note":{"resolved_target":"TX88213"}}`,
		"the candidates, nested":        `{"note":{"candidates":[{"candidate_id":"TX88213"}]}}`,
		"candidates that are no list":   `{"candidates":{"x":{"candidate_id":"TX88213"}}}`,
		"a member name with a slash":    `{"candidates/0":{"candidate_id":"TX88213"}}`,
		"a candidate ID with no list":   `{"candidate_id":"TX88213"}`,
		"an object key":                 `{"TX88213":"x"}`,
	} {
		err := payloadguard.CheckEvent(resolvedType, []byte(js))
		if !errors.Is(err, payloadguard.ErrDigitRun) {
			t.Errorf("%s: err %v, want ErrDigitRun", name, err)
		} else if strings.Contains(err.Error(), "88213") || strings.Contains(err.Error(), "4111") {
			t.Errorf("%s: the refusal quotes the value: %v", name, err)
		}
	}
	// A193's own two paths hold in every type, and A2159 adds nothing to them.
	if err := payloadguard.CheckEvent(resolvedType, []byte(`{"target_ref":"TX88213"}`)); err != nil {
		t.Errorf("target_ref: %v", err)
	}
}
