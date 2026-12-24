package intakeadapters

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// TRU-14, A1316: the winning PERMIT rule's params reach the intake as text, so a step that declares a policy param can be planned; a rule that is not a PERMIT, or has none, gives none.
func TestTheWinningPermitRulesParamsAreGivenAsText(t *testing.T) {
	res := policy.Result{Effect: policy.Permit, PermitMatched: true, Winner: &policy.Applied{RuleID: "r1", Effect: policy.Permit,
		Params: map[string]policy.Param{"queue": {Kind: policy.ParamString, Str: "QUEUE_A"}, "limit": {Kind: policy.ParamInteger, Int: 3}}}}
	got, err := answer(res, 100)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{"queue": "QUEUE_A", "limit": "3"}; !reflect.DeepEqual(got.PermitParams, want) {
		t.Fatalf("params %v, want %v", got.PermitParams, want)
	}
	res.Winner.Params = nil
	if got, _ := answer(res, 100); got.PermitParams != nil {
		t.Fatalf("a rule with no params gave %v", got.PermitParams)
	}
	rej := policy.Result{Effect: policy.Reject, Winner: &policy.Applied{RuleID: "r2", Effect: policy.Reject, Params: map[string]policy.Param{"queue": {Kind: policy.ParamString, Str: "QUEUE_A"}}}}
	if got, _ := answer(rej, 100); got.PermitParams != nil {
		t.Fatalf("a deny carried params %v", got.PermitParams)
	}
}
