package decide

import (
	"context"
	"errors"
)

var errNotEvaluated = errors.New("decide: nothing after T2 is evaluated for an evaluation that failed")

// EvaluationFailed is the ESCALATE for an evaluation that was run as often as the pack allows and never ended (A2315, OD-P-326; REQ-TRU-010; INV-16). It says that and nothing more: no layer of the authority was
// evaluated, and whatever the failed evaluation had read is not a basis. A resolved and an unresolved intent have the same answer.
func (a Admission) EvaluationFailed() (Decision, error) {
	version := 0
	if r, ok := a.Resolved(); ok {
		version = r.version
	} else if u, ok := a.Unresolved(); ok {
		version = u.version
	} else {
		return Decision{}, ErrZeroIntent
	}
	reason, err := Core("EVALUATION_FAILED")
	if err != nil {
		return Decision{}, err
	}
	return build(Escalate, version, Authority{Technical: NotEvaluated, Policy: NotEvaluated, Business: NotEvaluated}, []ReasonCode{reason})
}

// EvaluateFailed runs T1 and T2 of steps, the admitted intent and the session, and then gives the decision of admission's EvaluationFailed. No later step runs, so none is in the trace and what each step of PERD 23.3 may
// end an evaluation with is unchanged. A refusal or a failure at T1 or T2 is what it is in Evaluate.
func EvaluateFailed(ctx context.Context, intentVersion int, steps Steps, admission func() (Admission, error)) (Decision, []TraceEntry) {
	own := false
	d, trace := Evaluate(ctx, intentVersion, Steps{
		T1AdmittedIntent - 1: steps[T1AdmittedIntent-1],
		T2Session - 1:        steps[T2Session-1],
		T3WritesEnabled - 1:  func(context.Context) StepResult { own = true; return FailStep(errNotEvaluated) },
	})
	if !own || ctx.Err() != nil {
		return d, trace
	}
	a, err := admission()
	if err != nil {
		return d, trace
	}
	failed, err := a.EvaluationFailed()
	if err != nil || failed.intentVersion != intentVersion {
		return d, trace
	}
	return failed, trace[:T2Session]
}
