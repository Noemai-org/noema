package layer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/evidence/freshness"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const eventRefreshed = "EVIDENCE_REFRESHED"

// refreshed appends EVIDENCE_REFRESHED when this read replaces a fact that had grown older than its effective limit (EVD-02; REQ-CTX-003, INV-23, US-15). The older fact is the last one of the same
// source, record, scope, person, reader and correlation. It is an event and nothing else: the older item stays as it was, and no decision uses it again. A read that brought no fact refreshes nothing
// (INV-16), so its absence from the Record says so.
func (b *Builder) refreshed(ctx context.Context, tx pgx.Tx, o Observation, evidenceID string, status contracts.EnumsV1FactStatus) error {
	if status != contracts.EnumsV1FactStatusKNOWN {
		return nil
	}
	limit, by, err := freshness.Effective(freshness.Limits{Source: o.Src.SourceLimit, Profile: o.Src.ProfileLimit})
	if err != nil {
		return fmt.Errorf("%sthe limit of %s: %w", builderPrefix, evidenceID, err)
	}
	var prior string
	var readAt time.Time
	err = tx.QueryRow(ctx, `SELECT evidence_id, read_at FROM evidence_item
		WHERE tenant_id = $1 AND source = $2 AND source_record_id = $3 AND correlation_id = $4 AND resource_scope = $5 AND principal_scope = $6 AND read_by = $7 AND fact_status = $8 AND evidence_id <> $9
		ORDER BY read_at DESC, evidence_id DESC LIMIT 1`,
		o.TenantID, o.Source, o.SourceRecordID, o.CorrelationID, o.ResourceScope, o.PrincipalScope, o.ReadBy, string(contracts.EnumsV1FactStatusKNOWN), evidenceID).Scan(&prior, &readAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("%sthe fact %s replaces: %w", builderPrefix, evidenceID, err)
	}
	if freshness.Check(readAt, o.Read.ReadAt, limit) != freshness.Stale {
		return nil
	}
	if _, err := b.Rec.Append(ctx, tx, chain.Event{TenantID: o.TenantID, CorrelationID: o.CorrelationID, WrittenBy: emitter, Actor: emitter, EventType: eventRefreshed, ObjectRef: evidenceID,
		Payload: map[string]any{"evidence_id": evidenceID, "prior_evidence_id": prior, "source": o.Source, "fact_status": string(status), "limit_seconds": int64(limit / time.Second),
			"limit_set_by": string(by), "refreshed_at": o.Read.ReadAt.UTC().Format(tsLayout)}}); err != nil {
		return fmt.Errorf("%sappend %s: %w", builderPrefix, eventRefreshed, err)
	}
	return nil
}
