package replay

// REC-11 (N7), INV-16, INV-21: the policy stage's outcome of a combined evaluation, as T11 makes it. SYNTHETIC values.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

var oneRule = []decide.PolicyRuleVersion{{RuleID: "fin.pol.x", PolicyID: "fin.pol", Version: "3.1"}}

func TestStageOfIsTheOutcomeOfTheEffect(t *testing.T) {
	const now = 1000
	cases := []struct {
		name    string
		res     intake.PolicyEvaluation
		stage   string
		reasons []string
		bad     bool
	}{
		{"permit continues", intake.PolicyEvaluation{Effect: policy.Permit, ReasonCode: "fin.reason.permitted", Rules: oneRule, PermitMatched: true}, "CONTINUE", nil, false},
		{"permit with no rule is the default deny", intake.PolicyEvaluation{Effect: policy.Permit}, "REJECT", []string{"NO_PERMITTING_RULE"}, false},
		{"reject", intake.PolicyEvaluation{Effect: policy.Reject, ReasonCode: "PROHIBITED_CAPABILITY", Rules: oneRule}, "REJECT", []string{"PROHIBITED_CAPABILITY"}, false},
		{"reject with no reason is the default deny", intake.PolicyEvaluation{Effect: policy.Reject}, "REJECT", []string{"NO_PERMITTING_RULE"}, false},
		{"escalate", intake.PolicyEvaluation{Effect: policy.Escalate, ReasonCode: "fin.reason.x", Rules: oneRule}, "ESCALATE", []string{"fin.reason.x"}, false},
		{"escalate with no reason", intake.PolicyEvaluation{Effect: policy.Escalate, Rules: oneRule}, "ESCALATE", nil, false},
		{"confirm with a permit", intake.PolicyEvaluation{Effect: policy.Confirm, ReasonCode: "fin.reason.c", Rules: oneRule, PermitMatched: true}, "CONFIRM", []string{"fin.reason.c"}, false},
		{"confirm with no permit is the default deny", intake.PolicyEvaluation{Effect: policy.Confirm, ReasonCode: "fin.reason.c", Rules: oneRule}, "REJECT", []string{"NO_PERMITTING_RULE"}, false},
		{"wait", intake.PolicyEvaluation{Effect: policy.Wait, ReasonCode: "fin.reason.w", Rules: oneRule, ReevaluateAt: now + 60}, "WAIT", []string{"fin.reason.w"}, false},
		{"wait that is not in the future", intake.PolicyEvaluation{Effect: policy.Wait, ReasonCode: "fin.reason.w", Rules: oneRule, ReevaluateAt: now}, "", nil, true},
		{"no effect", intake.PolicyEvaluation{}, "", nil, true},
		{"an effect nobody knows", intake.PolicyEvaluation{Effect: "ALLOW"}, "", nil, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stage, reasons, err := stageOf(c.res, now)
			if c.bad {
				if err == nil {
					t.Fatalf("got %s %v, want an error", stage, reasons)
				}
				return
			}
			if err != nil || stage != c.stage || !reflect.DeepEqual(reasons, c.reasons) {
				t.Fatalf("got %s %v %v, want %s %v", stage, reasons, err, c.stage, c.reasons)
			}
		})
	}
}
