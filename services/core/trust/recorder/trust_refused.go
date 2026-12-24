package recorder

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// appendTrustRefused appends TRUST_REFUSED for a decision whose outcome is REJECT, the one PERD 23.1 defines as "not permitted", and nothing for any other (TRU-14; A205 Q4, Interim;
// REQ-TRU-001, REQ-TRU-002, REQ-AUD-001). It stands beside DECISION_MADE, never in place of it (A680): it names that decision, so it follows it, in the same transaction (A1290, EC-E16). The
// payload is the minimum, the decision and its reason codes: the gate step is in neither the request nor the decision, so it is not stated.
func (w *Writer) appendTrustRefused(ctx context.Context, tx pgx.Tx, r Request, decisionID string) error {
	if r.Decision.Outcome() != decide.Reject {
		return nil
	}
	if _, err := w.Appender.Append(ctx, tx, chain.Event{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: "TRUST_REFUSED", SchemaVersion: "4.11",
		ObjectRef: decisionID, Payload: map[string]any{"decision_id": decisionID, "reason_codes": reasonStrings(r.Decision)}}); err != nil {
		return fmt.Errorf("%sappend TRUST_REFUSED: %w", errPrefix, err)
	}
	return nil
}
