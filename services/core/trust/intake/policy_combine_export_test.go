package intake

// REC-11 (N7): the replay combines the answers of several capabilities with the same function the policy stage uses (A306, INV-21). SYNTHETIC values.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

func TestCombinePoliciesIsTheStagesOwnFunction(t *testing.T) {
	permit := PolicyEvaluation{Effect: policy.Permit, ReasonCode: "fin.reason.permitted", PermitMatched: true,
		Rules: []decide.PolicyRuleVersion{{RuleID: "r1", PolicyID: "fin.pol", Version: "3.1"}}, Versions: []decide.PolicyVersionRef{{PolicyID: "fin.pol", Version: "3.1"}}}
	reject := PolicyEvaluation{Effect: policy.Reject, ReasonCode: "PROHIBITED_CAPABILITY",
		Rules: []decide.PolicyRuleVersion{{RuleID: "r2", PolicyID: "fin.pol", Version: "3.1"}}, Versions: []decide.PolicyVersionRef{{PolicyID: "fin.pol", Version: "3.1"}}}
	for name, answers := range map[string][]PolicyEvaluation{
		"one permit":       {permit},
		"permit and deny":  {permit, reject},
		"deny and permit":  {reject, permit},
		"two permits":      {permit, permit},
		"default deny too": {{Effect: policy.Permit}, permit},
	} {
		t.Run(name, func(t *testing.T) {
			want, wantErr := combinePolicies(answers)
			got, err := CombinePolicies(answers)
			if !errors.Is(err, wantErr) || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v %v, want %+v %v", got, err, want, wantErr)
			}
		})
	}
	if got, _ := CombinePolicies([]PolicyEvaluation{permit, reject}); got.Effect != policy.Reject || got.ReasonCode != "PROHIBITED_CAPABILITY" {
		t.Fatalf("the most restrictive effect must win: %+v", got)
	}
	if _, err := CombinePolicies(nil); err == nil {
		t.Fatal("no answer was combined into one")
	}
}
