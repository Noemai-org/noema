package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// signalState asks the deterministic detectors about this request once per evaluation (A2411). With no port nothing is asked and nothing is raised (OD-P-424). The answer is read at T3, after T1
// and T2 have passed, so the session's tenant and principal are the ones the intent names (INV-12). A state outside the three is an error, never "none".
func (e *evaluation) signalState(ctx context.Context) (SignalState, error) {
	if e.svc.Signals == nil || e.intent == nil {
		return SignalNone, nil
	}
	s := e.req.Session
	state, err := e.svc.Signals.Signal(ctx, SignalQuery{TenantID: s.TenantID, PrincipalID: s.PrincipalID, IntentID: e.intent.IntentID, IntentVersion: e.intent.Version})
	if err != nil {
		return SignalNone, err
	}
	switch state {
	case SignalNone, SignalProven, SignalUnresolved:
		return state, nil
	}
	return SignalNone, ErrSignalState
}

// refuseOnSignal is the REJECT a proven signal gives, at T4 (A2411).
func (e *evaluation) refuseOnSignal() decide.StepResult {
	d, err := decide.RefuseOnSecuritySignal(e.version)
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}

// holdOnSignal is the UNKNOWN an unresolved signal gives (A2411), at T3.
func (e *evaluation) holdOnSignal() decide.StepResult {
	d, err := decide.HoldOnSecuritySignal(e.version)
	if err != nil {
		return decide.FailStep(err)
	}
	return decide.Stop(d)
}
