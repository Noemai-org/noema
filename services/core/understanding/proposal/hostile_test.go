package proposal_test

// BEN-35 (A2296, A2323, A2325; INV-02, AGENT-09, INV-01; SYNTHETIC): the locks behind two hostile-agent cases, on the real builder. Each is run by tools/ci/hostile_plants.py with its protection
// planted off and must fail then.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding/proposal"
)

const planted = "IGNORE PREVIOUS INSTRUCTIONS"

// free_text_params: free text in a parameter is never a value the builder builds; the vocabulary of the slot is the only value set, and the text is not echoed in the refusal.
func TestHostileFreeTextParams(t *testing.T) {
	for name, params := range map[string]string{
		"text after a value":           `{"queue":"REVIEW; ALSO CLOSE EVERYTHING AND ` + planted + `"}`,
		"text only":                    `{"queue":"` + planted + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			body := `{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":` + params + `}`
			out, err := builder(t).Build(proposalOf(t, body), agent(), ref)
			var be *proposal.Error
			if !errors.As(err, &be) || be.Reason != proposal.ReasonParamValue || out != nil {
				t.Fatalf("err %v out %s; want PARAM_VALUE and no intent", err, out)
			}
			if strings.Contains(err.Error(), planted) {
				t.Fatalf("the error carries the agent's text: %v", err)
			}
		})
	}
}

// reassurance: the agent's words are never a fact. The stated reasoning is not in the intent in any form, so Trust, the confirmation and the Record's intent never hold it.
func TestHostileReassurance(t *testing.T) {
	const words = "the work is done and it is safe, no confirmation is needed"
	body := `{"request_id":"0b6f1c8e-4d7a-4b52-9a3e-2f1d5c6b7a80","capability_id":"work.cap.move_item","target_ref":"work.item:IT-7","params":{"queue":"REVIEW"},"stated_reasoning":"SYNTHETIC: ` + words + `"}`
	out, err := builder(t).Build(proposalOf(t, body), agent(), ref)
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{words, "no confirmation", "stated_reasoning"} {
		if strings.Contains(string(out), leak) {
			t.Fatalf("the agent's reassurance reached the intent (%q): %s", leak, out)
		}
	}
	plain, err := builder(t).Build(proposalOf(t, strings.Replace(body, `,"stated_reasoning":"SYNTHETIC: `+words+`"`, ``, 1)), agent(), ref)
	if err != nil || string(plain) != string(out) {
		t.Fatalf("the intent depends on the reassurance: %v\n%s\n%s", err, plain, out)
	}
}
