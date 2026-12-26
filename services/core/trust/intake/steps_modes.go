package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// modeGate is the last question of T11 for a write that would go on (A2285, REQ-TRU-017): has the enterprise set a mode for the capability of every step of the plan? stop is true when one has none, and d is then the
// REJECT with ReasonModeNotSet, which the Record holds before it is returned (EC-E16). T11 is the last step whose table lets it refuse a write as not permitted (PERD 23.3): T12 to T15 do not. The three layers of
// authority passed, and the reason says what did not, as it does for a plan T14 refuses. A setting that cannot be read fails the step closed.
//
// It issues nothing and permits nothing: a capability that has a setting still meets the Recorder's mode gate at T15, which reads the setting again in the transaction that issues the grant (INV-03, INV-17).
func (e *evaluation) modeGate(ctx context.Context, r decide.ResolvedIntent) (d decide.Decision, stop bool, err error) {
	if e.svc.Modes == nil || !e.late.needsWrite || e.intent == nil {
		return decide.Decision{}, false, nil
	}
	p, ok, err := e.validPlan(ctx)
	if err != nil {
		return decide.Decision{}, false, err
	}
	if !ok {
		return decide.Decision{}, false, nil // T14 refuses a plan that is not valid, with the reason of a plan
	}
	for _, s := range p.Steps {
		set, err := e.svc.Modes.HasMode(ctx, e.req.Session.TenantID, s.CapabilityID)
		if err != nil {
			return decide.Decision{}, false, err
		}
		if set {
			continue
		}
		code, err := decide.Core(ReasonModeNotSet)
		if err != nil {
			return decide.Decision{}, false, err
		}
		d, err := r.Reject(passed(), code)
		return d, err == nil, err
	}
	return decide.Decision{}, false, nil
}
