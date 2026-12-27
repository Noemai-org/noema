package reconstruct

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// A2303 (TRU-08; REQ-AUD-003, REQ-TRU-005; AGENT-15): an evaluation that matched no rule has an event of its own, and POLICY_EVALUATED always names a rule. SYNTHETIC data only.
func TestAnEvaluationThatMatchedNoRuleIsServedUnderItsOwnType(t *testing.T) {
	good := map[string]any{"policy_id": "syn.policy", "policy_version": "syn.policy@1.0.0"}
	if out, defined := servePayload("POLICY_NO_RULE_MATCHED", good); !defined || out.omitted || !reflect.DeepEqual(out.payload, good) {
		t.Fatalf("defined %v, %+v; want the version that was evaluated", defined, out)
	}
	if out, defined := servePayload("POLICY_EVALUATED", with(good, "rule_ids", []any{})); !defined || !out.omitted || out.payload != nil {
		t.Errorf("a POLICY_EVALUATED payload with no rule is served: defined %v, %+v", defined, out)
	}
	if out, defined := servePayload("POLICY_NO_RULE_MATCHED", map[string]any{"policy_id": "syn.policy"}); !defined || !out.omitted || out.payload != nil {
		t.Errorf("a payload without its version is served: defined %v, %+v", defined, out)
	}
}

func TestTheChainKnowsTheTypeOfAnEvaluationThatMatchedNoRule(t *testing.T) {
	n := 0
	for _, et := range chain.EventTypesV4() {
		if et == "POLICY_NO_RULE_MATCHED" {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the chain lists POLICY_NO_RULE_MATCHED %d times, want 1 (A2303)", n)
	}
}
