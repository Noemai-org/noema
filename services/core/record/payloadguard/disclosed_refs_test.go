package payloadguard_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/payloadguard"
)

const explainedType = "EXPLANATION_RENDERED"

// A2318, A2159, A193 (REQ-AUD-002, REQ-AUD-003): an explanation names the reference the target minted in the disclosed_refs of a claim, in the shape and with the limits of a resolution. Nowhere else.
func TestAnExplanationNamesATargetsReferenceInItsDisclosedRefs(t *testing.T) {
	for name, js := range map[string]string{
		"one reference":                `{"claims":[{"disclosed_refs":["test.transaction:TX88213"]}]}`,
		"two claims, two refs":         `{"claims":[{"disclosed_refs":["test.transaction:TX4411"]},{"disclosed_refs":["test.transaction:TX4411","test.transaction:TX88213"]}]}`,
		"ten digits":                   `{"claims":[{"disclosed_refs":["test.transaction:TX0000123456"]}]}`,
		"a typed one of 64 characters": `{"claims":[{"disclosed_refs":["test.transaction:` + strings.Repeat("a", 42) + `12345"]}]}`,
	} {
		if err := payloadguard.CheckEvent(explainedType, []byte(js)); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
		if got := payloadguard.ScanEvent(explainedType, "exp_synth0001", []byte(js)); len(got) != 0 {
			t.Errorf("%s: the scan of the Record finds %v", name, got)
		}
		for _, other := range []string{"", "DECISION_MADE", "CLARIFICATION_REQUESTED", "CANDIDATES_RESOLVED", "EXPLANATION_BLOCKED", explainedType + " "} {
			if err := payloadguard.CheckEvent(other, []byte(js)); !errors.Is(err, payloadguard.ErrDigitRun) {
				t.Errorf("%s in an event of type %q: err %v, want ErrDigitRun", name, other, err)
			}
		}
		if err := payloadguard.Check([]byte(js)); !errors.Is(err, payloadguard.ErrDigitRun) {
			t.Errorf("%s with no event type: err %v, want ErrDigitRun", name, err)
		}
	}
}

// A2318 (INV-25, AGENT-13): the rest of the event, and every other shape in the list, is refused as before.
func TestAnExplanationIsHeldToTheDigitRuleEverywhereElse(t *testing.T) {
	for name, js := range map[string]string{
		"a space":                       `{"claims":[{"disclosed_refs":["4111 1111 1111 1111"]}]}`,
		"a bare 16-digit number":        `{"claims":[{"disclosed_refs":["4111111111111111"]}]}`, // C1, SR2 on noema#1929: the recorder writes only the typed form, so the guard admits only that
		"a bare token with digits":      `{"claims":[{"disclosed_refs":["` + strings.Repeat("a", 59) + `12345"]}]}`,
		"a typed form with no kind":     `{"claims":[{"disclosed_refs":["fin:TX88213"]}]}`,
		"a space at the end":            `{"claims":[{"disclosed_refs":["TX88213 "]}]}`,
		"a new line at the end":         `{"claims":[{"disclosed_refs":["TX88213\n"]}]}`,
		"65 characters":                 `{"claims":[{"disclosed_refs":["` + strings.Repeat("a", 60) + `12345"]}]}`,
		"digits of another script":      `{"claims":[{"disclosed_refs":["TX٨٨٢١٣"]}]}`,
		"the second of two":             `{"claims":[{"disclosed_refs":["TX88212","TX 88213"]}]}`,
		"the text":                      `{"claims":[{"text":"TX88213"}]}`,
		"a fact id":                     `{"claims":[{"fact_ids":["TX88213"]}]}`,
		"the refs, not a list":          `{"claims":[{"disclosed_refs":"TX88213"}]}`,
		"an object in the list":         `{"claims":[{"disclosed_refs":[{"ref":"TX88213"}]}]}`,
		"a list in the list":            `{"claims":[{"disclosed_refs":[["TX88213"]]}]}`,
		"the refs with no claim":        `{"disclosed_refs":["TX88213"]}`,
		"the refs below a claim":        `{"claims":[{"note":{"disclosed_refs":["TX88213"]}}]}`,
		"the claims, nested":            `{"answer":{"claims":[{"disclosed_refs":["TX88213"]}]}}`,
		"claims that are no list":       `{"claims":{"x":{"disclosed_refs":["TX88213"]}}}`,
		"a member name with a slash":    `{"claims/0":{"disclosed_refs":["TX88213"]}}`,
		"the member of a resolution":    `{"resolved_target":"TX88213"}`,
		"the candidate of a resolution": `{"candidates":[{"candidate_id":"TX88213"}]}`,
		"an object key":                 `{"claims":[{"TX88213":"x"}]}`,
	} {
		err := payloadguard.CheckEvent(explainedType, []byte(js))
		if !errors.Is(err, payloadguard.ErrDigitRun) {
			t.Errorf("%s: err %v, want ErrDigitRun", name, err)
		} else if strings.Contains(err.Error(), "88213") || strings.Contains(err.Error(), "4111") {
			t.Errorf("%s: the refusal quotes the value: %v", name, err)
		}
	}
}
