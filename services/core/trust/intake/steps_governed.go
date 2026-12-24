package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/finality"
)

// governedGate is the end of T11 for a write whose plan has a governed step (GW1, A1320; REQ-TRU-014, INV-32, INV-31, INV-20). The policy has permitted; the finality table now says whether a
// correction may be asked for. It asks the plan once (the plan T13 and T14 use), then the Governed port once for the plan's one write step:
//
//	ELIGIBLE: the evaluation goes on, with the reservation T15 will make in the decision's own transaction (A1130);
//	REJECT: the effect is confirmed or a correction already exists, with the pack reason code the answer carries (T11 may end in REJECT);
//	ESCALATE: a person decides, with the pack reason code the answer carries; a missing code is a defect and fails closed;
//	WAIT: the table says wait with a watch. T11's WAIT needs a deadline Trust does not hold, so the safer reading applies (AGENT-20): a person decides, with the code of an absence that is not established.
//
// An answer the gate does not know is an error and the step fails closed. A capability the port does not govern passes through untouched. With no Governed port nothing is asked.
func (e *evaluation) governedGate(ctx context.Context, r decide.ResolvedIntent) (d decide.Decision, stop bool, err error) {
	if e.svc.Governed == nil || !e.late.needsWrite || e.intent == nil {
		return decide.Decision{}, false, nil
	}
	p, ok, err := e.validPlan(ctx)
	if err != nil {
		return decide.Decision{}, false, err
	}
	if !ok || len(p.Steps) != 1 {
		return decide.Decision{}, false, nil // T14 refuses a plan that is not one write step; nothing governed is asked of a plan that is not one
	}
	s := p.Steps[0]
	ans, err := e.svc.Governed.Evaluate(ctx, GovernedQuery{TenantID: e.req.Session.TenantID, PrincipalID: e.intent.PrincipalID, IntentID: e.intentID, CapabilityID: s.CapabilityID,
		SnapshotID: e.snapshotID, Classification: string(e.classification), Step: s, Original: e.original, Now: e.now})
	if err != nil {
		return decide.Decision{}, false, err
	}
	if !ans.Governed {
		return decide.Decision{}, false, nil
	}
	e.late.governedWrite = true // A1436: whatever this answer is, the write is governed
	switch ans.Disposition {
	case finality.Eligible:
		if ans.ReasonCode != "" || ans.Reserve < 0 || (ans.Reserve > 0 && ans.Unit == "") {
			return decide.Decision{}, false, errAnswer
		}
		e.late.confirmRequired = ans.Confirm
		if ans.Reserve > 0 {
			e.late.reservation, e.late.reservationStep = &RecordReservation{Unit: ans.Unit, Magnitude: ans.Reserve}, 0
		}
		return decide.Decision{}, false, nil
	case finality.Reject:
		code, err := packReason(ans.ReasonCode)
		if err != nil {
			return decide.Decision{}, false, err
		}
		d, err := r.Reject(layers(decide.Fail), code)
		return d, err == nil, err
	case finality.Escalate, finality.Wait:
		code, err := packReason(ans.ReasonCode)
		if err != nil {
			return decide.Decision{}, false, err
		}
		d, err := r.Escalate(layers(decide.Fail), code)
		e.late.governedEscalate = err == nil // A1405: this ESCALATE is a Record-only handoff
		return d, err == nil, err
	}
	return decide.Decision{}, false, errAnswer
}
