package recorder

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// TRU-06 (REQ-TRU-006, REQ-AUD-001; PERD 23.5; EC-E16): the clocks T12 evaluated, recorded with the decision they led to. One SLA_EVALUATED for each clock, in the decision's own transaction, after
// the policy (T11) and before DECISION_MADE. The event holds the clock and not its routing (A1862, A1887). A decision that evaluated no clock writes none, and a stored decision (a replay) writes none again.

// checkSLAEvaluations refuses a Request whose clock evaluations are malformed, are not of the Request's own tenant and correlation, or name one clock twice, before anything is written.
func checkSLAEvaluations(r Request) error {
	seen := map[contracts.CommonV1PackId]bool{}
	for _, e := range r.SLAEvaluations {
		if e.TenantID != r.TenantID || e.CorrelationID != r.CorrelationID {
			return fmt.Errorf("%w: a clock evaluation is not of this decision's tenant and correlation", ErrRequest)
		}
		if err := checkSLARequest(e); err != nil {
			return err
		}
		if seen[e.Evaluation.Status.ClockID] {
			return fmt.Errorf("%w: one clock is evaluated twice", ErrRequest)
		}
		seen[e.Evaluation.Status.ClockID] = true
	}
	return nil
}

// appendSLAEvaluations appends the events in the order of the clocks. The first failure is returned and the caller rolls the decision back.
func (w *Writer) appendSLAEvaluations(ctx context.Context, tx pgx.Tx, r Request) error {
	for _, e := range r.SLAEvaluations {
		if err := w.AppendSLAEvaluated(ctx, tx, e); err != nil {
			return err
		}
	}
	return nil
}
