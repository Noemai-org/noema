package intake

// TRU-08 (REQ-TRU-007, REQ-AUD-001; INV-09, INV-16): T11 records the policy versions it used in the evaluated set, also when no rule of them matched, so that the Record can say which policy was asked.

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

func TestT11RecordsTheVersionsItUsedAlsoWhenNoRuleMatched(t *testing.T) {
	for name, p := range map[string]PolicyEvaluation{"no rule matched": {Effect: policy.Reject, ReasonCode: policy.NoPermittingRule, Versions: vers}, "a rule decided": decided(policy.Permit, "")} {
		ev := newEv(t, &fake{pol: p})
		recordEvidence(t, ev)
		run(t, ev, decide.T11Policy)
		if got := ev.bb.Sealed().PolicyVersions(); len(vers) == 0 || !reflect.DeepEqual(got, vers) { // what the Recorder is handed is the sealed copy
			t.Errorf("%s: the evaluated set holds the versions %v, want %v", name, got, vers)
		}
	}
}

func TestT11RefusesAnAnswerWhoseVersionIsNotNamed(t *testing.T) { // INV-16
	for _, v := range []decide.PolicyVersionRef{{PolicyID: "", Version: "3.1"}, {PolicyID: "pol", Version: ""}} {
		p := decided(policy.Permit, "")
		p.Versions = []decide.PolicyVersionRef{v}
		ev := newEv(t, &fake{pol: p})
		recordEvidence(t, ev)
		d, trace := run(t, ev, decide.T11Policy)
		failedClosed(t, "a version with an empty part", d, trace, decide.T11Policy)
		if err := ev.bb.RecordPolicy(nil); errors.Is(err, decide.ErrBasisRecorded) {
			t.Error("the refused answer was recorded")
		}
	}
}
