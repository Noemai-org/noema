package intake

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// EscalateFailed records the decision about an action whose evaluation kept failing (A2315, OD-P-326; REQ-TRU-010, REQ-TRU-001; INV-01, INV-12, INV-16, INV-25; EC-E16): ESCALATE EVALUATION_FAILED, a handoff. Trust
// checks that the intent is the session's own and still the latest one, as for any evaluation (T1, T2), and evaluates nothing else: the basis is null, no target is confirmed, and there is no step and no grant. The
// kill switch and the modes stop writes, and this is none; the Recorder puts the mode in force on the handoff as it always does. r.TurnID keys the decision, so asking again finds the one that is recorded. The key is
// the failure's own and not the evaluation's, which may have recorded a decision before it failed. An intent that is refused is the REJECT it always is, and a Record that is away gives an UNKNOWN: neither is a handoff.
func (s *Service) EscalateFailed(ctx context.Context, r Request) (Result, error) {
	if err := s.configured(); err != nil {
		return Result{}, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return Result{}, ErrNoDeadline
	}
	intentID, version, err := contracts.ParseIntentRef(r.IntentRef)
	if err != nil {
		return Result{}, fmt.Errorf("intake: %w", err)
	}
	e, err := s.newEvaluation(r, intentID, version)
	if err != nil {
		return Result{}, err
	}
	d, trace := decide.EvaluateFailed(ctx, e.version, e.steps(), e.admit)
	return e.finish(ctx, d, trace), nil
}
