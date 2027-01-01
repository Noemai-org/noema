package decide_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// A2315 (OD-P-326; REQ-TRU-002, REQ-TRU-010, INV-16): the decision of a failed evaluation is ESCALATE EVALUATION_FAILED with no layer evaluated, for a resolved and an unresolved intent, after T1 and T2 only.
func TestA2315AFailedEvaluationIsAnEscalateThatClaimsNothing(t *testing.T) {
	goesOn := func(context.Context) decide.StepResult { return decide.Continue() }
	for name, v := range map[string]decide.IntentView{"resolved": {Version: 3}, "unresolved": {Version: 3, MaterialFlags: []string{"SYNTHETIC_FLAG"}}} {
		d, trace := decide.EvaluateFailed(context.Background(), 3, decide.Steps{goesOn, goesOn}, func() (decide.Admission, error) { return decide.Admit(v), nil })
		want := decide.Authority{Technical: decide.NotEvaluated, Policy: decide.NotEvaluated, Business: decide.NotEvaluated}
		if r := d.Reasons(); d.Outcome() != decide.Escalate || d.Authority() != want || len(r) != 1 || r[0].String() != "EVALUATION_FAILED" || d.HasCompleteBasis() || len(trace) != 2 {
			t.Errorf("%s: %s %v %v, trace %v", name, d.Outcome(), d.Authority(), r, trace)
		}
	}
}

func TestA2315AnythingThatGoesWrongIsNotAHandoff(t *testing.T) {
	goesOn := func(context.Context) decide.StepResult { return decide.Continue() }
	fails := func(context.Context) decide.StepResult { return decide.FailStep(errors.New("synthetic")) }
	admit := func(version int) func() (decide.Admission, error) {
		return func() (decide.Admission, error) { return decide.Admit(decide.IntentView{Version: version}), nil }
	}
	late, cancel := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancel()
	for name, run := range map[string]func() (decide.Decision, []decide.TraceEntry){
		"T1 fails": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(context.Background(), 1, decide.Steps{fails, goesOn}, admit(1))
		},
		"T2 fails": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(context.Background(), 1, decide.Steps{goesOn, fails}, admit(1))
		},
		"no T2": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(context.Background(), 1, decide.Steps{goesOn}, admit(1))
		},
		"no time left": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(late, 1, decide.Steps{goesOn, goesOn}, admit(1))
		},
		"another version": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(context.Background(), 1, decide.Steps{goesOn, goesOn}, admit(2))
		},
		"no view": func() (decide.Decision, []decide.TraceEntry) {
			return decide.EvaluateFailed(context.Background(), 1, decide.Steps{goesOn, goesOn}, func() (decide.Admission, error) { return decide.Admission{}, errors.New("synthetic") })
		},
	} {
		if d, _ := run(); d.Outcome() != decide.Unknown {
			t.Errorf("%s: %s, want UNKNOWN", name, d.Outcome())
		}
	}
	if _, err := (decide.Admission{}).EvaluationFailed(); !errors.Is(err, decide.ErrZeroIntent) {
		t.Errorf("no admission: %v", err)
	}
}
