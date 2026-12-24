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
	if ctx.Err() == nil { // red: the race loser stays UNKNOWN
		return d, trace
	}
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
