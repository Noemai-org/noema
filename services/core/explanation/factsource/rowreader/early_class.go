package rowreader

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

const (
	earlySQL = `SELECT json #>> '{authority,technical}', json #>> '{authority,policy}', json #>> '{authority,business}', (json ->> 'issued_at')::timestamptz
		FROM decision_record WHERE tenant_id = $1 AND decision_id = $2`
	latestSnapshotSQL = `SELECT reconciliation_classification, sealed_at FROM context_snapshot
		WHERE tenant_id = $1 AND correlation_id = $2 AND sealed_at <= $3 ORDER BY sealed_at DESC, snapshot_id LIMIT 2`
)

// earlyClass gives the state of a handoff that names no snapshot. Trust records every ESCALATE it reaches before the policy with a null basis (A663), and T10, which reads the state, is before it.
// The three results say which: a PASS of ownership with the policy not evaluated is T10's and no other step's, and T10 read the snapshot sealed for this evaluation, which is the newest of the
// investigation when the decision was issued. Any other handoff rests on no state, so it has none and is not explained: an earlier turn's evidence was read for another question.
func (r *Reader) earlyClass(ctx context.Context, tx pgx.Tx, tenantID string, out *Rows) error {
	var technical, policy, business string
	var issued time.Time
	if err := tx.QueryRow(ctx, earlySQL, tenantID, out.DecisionID).Scan(&technical, &policy, &business, &issued); err != nil {
		return wrapped(ErrStore, err)
	}
	pass := string(contracts.EnumsV1AuthorityResultPASS)
	if technical != pass || business != pass || policy != string(contracts.EnumsV1AuthorityResultNOTEVALUATED) {
		return nil
	}
	rows, err := tx.Query(ctx, latestSnapshotSQL, tenantID, out.CorrelationID, issued)
	if err != nil {
		return wrapped(ErrStore, err)
	}
	type sealed struct {
		class string
		at    time.Time
	}
	found, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (s sealed, err error) { return s, row.Scan(&s.class, &s.at) })
	switch {
	case err != nil:
		return wrapped(ErrStore, err)
	case len(found) == 0:
		return ErrNoClassification
	case len(found) > 1 && found[0].at.Equal(found[1].at) && found[0].class != found[1].class:
		return ErrAmbiguous
	}
	out.Classification = found[0].class
	return nil
}
