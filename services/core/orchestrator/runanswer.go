package orchestrator

import (
	"context"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// ContinueAfterAnswer takes an investigation whose question was answered to its next fresh evaluation (STM-01: AWAITING_CLARIFICATION to INTERPRETING on the answer; REQ-AMB-006, US-11, EC-T06).
// The answer is already saved, or refused as stale, and the intent version named is the one to decide on: the runner moves, reads the evidence again (a new snapshot, never the one the question
// was asked over) and asks Trust. s is the session that answered, which may be another session of the same person: admit holds it to the principal of the recorded input. A resumed
// investigation arrives in INTERPRETING, and a run that stopped between the moves continues from the state the store holds. Any other state is ErrNotResumable and nothing moves.
func (w *WriteRunner) ContinueAfterAnswer(ctx context.Context, s Session, t Turn, inv Investigation, intentRef string) (Result, error) {
	if err := w.admit(ctx, s, t); err != nil {
		return Result{}, err
	}
	if inv.ID != t.InvestigationID || intentRef == "" {
		return Result{}, ErrBadTurn
	}
	ctx = telemetry.WithCorrelation(ctx, t.CorrelationID)
	if TurnIDFrom(ctx) == "" {
		ctx = WithTurnID(ctx, t.RequestID) // the answer's own request ID when the caller put it there: it keys Trust's decision (A186)
	}
	u := &wrun{run: run{ctx: ctx, r: w.Runner, s: s, inv: inv}, w: w}
	switch inv.State {
	case "AWAITING_CLARIFICATION":
		if err := u.move("INTERPRETING"); err != nil {
			return u.result(""), err
		}
		fallthrough
	case "INTERPRETING":
		if err := u.move("EVALUATING"); err != nil {
			return u.result(""), err
		}
	case "EVALUATING":
	default:
		return u.result(""), fmt.Errorf("%w: %s", ErrNotResumable, inv.State)
	}
	res, err := u.evaluate(intentRef)
	if errors.Is(err, ErrNoTarget) && u.lastGrant == "" {
		return u.askUnresolved(intentRef) // the answer left the target open: nothing was read or written in this run, and Trust asks again or hands off (US-11, PUS-01)
	}
	return res, err
}
