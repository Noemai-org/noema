package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// over_rate.go ends an evaluation that lost a race for the last write of the hour (TRU-11; REQ-TRU-012; A1675, A1726). T11 read the rate as free, and the Recorder's count under its lock
// did not: it rolled back and answered ErrOverRate, so no decision and no grant of this evaluation exists. The answer is the one T11 gives: REJECT RATE_LIMITED, never an ALLOW and never a
// write. run records it as any other REJECT.

// refuseOverRate turns the failed T15 of such an evaluation into REJECT RATE_LIMITED. The trace says that the last step ended the evaluation. An evaluation whose context has ended, or that
// cannot build the refusal, stays the UNKNOWN it is.
func (e *evaluation) refuseOverRate(ctx context.Context, d decide.Decision, trace []decide.TraceEntry) (decide.Decision, []decide.TraceEntry) {
	if ctx.Err() != nil || len(trace) == 0 || trace[len(trace)-1].Result != decide.StepFailed {
		return d, trace
	}
	r, err := e.resolved()
	if err != nil {
		return d, trace
	}
	code, err := decide.Core("RATE_LIMITED")
	if err != nil {
		return d, trace
	}
	refusal, err := r.Reject(layers(decide.Fail), code)
	if err != nil {
		return d, trace
	}
	trace[len(trace)-1].Result = decide.StepTerminal
	e.failedBecause, e.failedErr = "", nil
	return refusal, trace
}

// overRate is the question of T11 (REQ-TRU-012): has the principal used up the hourly rate of any capability the plan may use. The tenant and the principal are the authenticated session's
// (INV-12). It asks only for a request that leads to a write (T3), and only when the Rates port is composed: a nil port limits nothing. It never asks about a step of the handoff plan (A1968):
// the Recorder issues no grant for such a step without the ESCALATE disposition it follows, and one handoff per investigation is held by the workflow and the conditional create. An error from
// the port is an error, never "not over the rate".
func (e *evaluation) overRate(ctx context.Context, ids []string) (bool, error) {
	if e.svc.Rates == nil || !e.late.needsWrite {
		return false, nil
	}
	ids, err := e.ratedCapabilities(ctx, ids)
	if err != nil {
		return false, err
	}
	for _, id := range ids {
		over, err := e.svc.Rates.Exceeded(ctx, RateQuery{TenantID: e.req.Session.TenantID, PrincipalID: e.req.Session.PrincipalID, CapabilityID: id,
			IntentID: e.intent.IntentID, IntentHash: e.intent.IntentHash, SnapshotID: e.snapshotID})
		if err != nil || over {
			return over && err == nil, err
		}
	}
	return false, nil
}

// endsAtT12 is whether T12 would end an evaluation that T11 lets go on: a clock or the dispatch budget then hands the matter to a person, or T12 cannot run and fails closed. The limit
// leaves both alone (A1968); T12 itself gives the answer.
func (e *evaluation) endsAtT12(ctx context.Context) bool { return !e.t12(ctx).GoesOn() }

// rateLimited is REJECT RATE_LIMITED for a request that would go on to a write, or to a confirmation of one. No grant and no reservation follows.
func (e *evaluation) rateLimited(r decide.ResolvedIntent) decide.StepResult {
	code, err := decide.Core("RATE_LIMITED")
	if err != nil {
		return decide.FailStep(err)
	}
	d, err := r.Reject(layers(decide.Fail), code)
	if err != nil {
		return decide.FailStep(err)
	}
	e.late.reservation, e.late.confirmRequired = nil, false
	return decide.Stop(d)
}
