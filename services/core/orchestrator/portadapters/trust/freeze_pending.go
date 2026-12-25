package trustport

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

// RES-02, RES-04 (REQ-RES-002, INV-20; EC-E16; A793, A794, A831): the freeze row inside the decision's own transaction. The Writer appends the event; this file says whether one is needed.

var _ recorder.FreezeRows = (*FreezeRow)(nil)

var errNoRecordReader = errors.New("trustport: no Record reader for the tenant")

// payloadContentHash is the member of a freeze row that says which evidence it was found on.
const payloadContentHash = "evidence_content_hash"

// PendingFreeze returns the CONTRADICTION_FREEZE_SET event the target needs, or nil when a SET of the same cause is already open for it, or when an operator cleared the last one and the evidence is
// still what the operator cleared (A1966). The two causes are separate rows (A831): an open
// contradiction does not stand in for a compensation freeze, because clearing the first must never lift the second. It first takes, in tx, the lock RecordFreezeCleared takes, so that decisions about
// one target follow each other: the next one reads after the first has committed and finds its row. Anything the Record cannot answer is an error.
func (f *FreezeRow) PendingFreeze(ctx context.Context, tx pgx.Tx, s reconcile.FreezeSet) (*chain.Event, error) {
	if err := f.ready(); err != nil {
		return nil, err
	}
	ev, err := freezeSetEvent(s)
	if err != nil {
		return nil, err
	}
	if err := lockFreeze(ctx, tx, s.TenantID, s.Target); err != nil {
		return nil, err
	}
	v, err := f.view(ctx, s.TenantID, s.Target)
	if err != nil {
		return nil, err
	}
	if _, open := v.Open(s.Cause.OrDefault()); open {
		return nil, nil
	}
	if s.Cause == reconcile.CauseCompensation && v.operatorCleared(s.EvidenceContentHash) {
		return nil, nil
	}
	return &ev, nil
}

// lockFreeze serialises the writers of one target's freeze rows until the transaction ends.
func lockFreeze(ctx context.Context, tx pgx.Tx, tenantID, target string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, tenantID+"/freeze/"+target); err != nil {
		return fmt.Errorf("trustport: lock the freeze row: %w", err)
	}
	return nil
}

// view reads the target's freeze rows, as the tenant's own read login, by the target and not through the whole chain (DEBT-60).
func (f *FreezeRow) view(ctx context.Context, tenantID, target string) (freezeView, error) {
	q := f.c.Reads(tenantID)
	if q == nil {
		return freezeView{}, errNoRecordReader
	}
	rows, err := chain.ReadFreezes(ctx, q, freezeObjectRef(target))
	if err != nil {
		return freezeView{}, fmt.Errorf("trustport: read the freeze row: %w", err)
	}
	return freezeViewOf(rows, target)
}

// chainView reads the target's freeze rows with the whole chain they stand in: a clearing by Trust also needs the decisions recorded after the row.
func (f *FreezeRow) chainView(ctx context.Context, tenantID, target string) (freezeView, []chain.Row, error) {
	q := f.c.Reads(tenantID)
	if q == nil {
		return freezeView{}, nil, errNoRecordReader
	}
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return freezeView{}, nil, fmt.Errorf("trustport: read the freeze row: %w", err)
	}
	v, err := freezeViewOf(rows, target)
	return v, rows, err
}

// freezeSetEvent is the CONTRADICTION_FREEZE_SET event of a freeze. A freeze that names no investigation, or a cause that is neither of the two, gives none.
func freezeSetEvent(s reconcile.FreezeSet) (chain.Event, error) {
	if s.CorrelationID == "" {
		return chain.Event{}, ErrFreezeCorrelation // the SET names the investigation it belongs to: a SET that names none is not written
	}
	cause := s.Cause.OrDefault()
	if !cause.Valid() {
		return chain.Event{}, ErrFreezeCause
	}
	payload := map[string]any{"target_ref": s.Target, "cause": string(cause), "ruleset_id": s.RulesetID, "rule_id": s.RuleID, "evidence": citedEvidence(s.Evidence), "labels": s.Labels}
	if s.EvidenceContentHash != "" {
		payload[payloadContentHash] = s.EvidenceContentHash
	}
	return chain.Event{TenantID: s.TenantID, CorrelationID: s.CorrelationID, WrittenBy: freezeEmitter, Actor: freezeEmitter, EventType: eventSet, ObjectRef: freezeObjectRef(s.Target), Payload: payload}, nil
}

// citedEvidence splits the reconciler's name for an item, `<evidence ID>/<entity>`, into its two parts. The Record takes a string with five digits in a row only when the whole string is one of its IDs, and
// a minted ID can hold such a run: joined to the entity, it would lose the freeze and the decision with it (INV-20).
func citedEvidence(items []string) []map[string]string {
	out := make([]map[string]string, 0, len(items))
	for _, it := range items {
		id, entity, _ := strings.Cut(it, "/")
		cited := map[string]string{"evidence_id": id}
		if entity != "" {
			cited["entity"] = entity
		}
		out = append(out, cited)
	}
	return out
}
