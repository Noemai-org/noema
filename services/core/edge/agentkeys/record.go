package agentkeys

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The Record side of the reload (OD-P-228 point 5; BEN-39 P4): AGENT_KEY_LIST_STATE_CHANGED, record-event.v6, written by core-edge as itself (actor = written_by),
// with the tenant's own id as the object the event is about. Each event is its own transaction, so a failed append stores nothing and the Reloader holds the
// list back (Record first).

const (
	recordEmitter       = "core-edge"
	eventKeyListChanged = "AGENT_KEY_LIST_STATE_CHANGED"
)

// RecordChanges is the production ChangeRecorder. Pools holds, per served tenant, a pool that logs in as that tenant's core-edge emitter login (migration
// 0011): the database binds the write to the tenant and the emitter. Correlation mints a fresh correlation id per event (a list change belongs to no request).
type RecordChanges struct {
	Pools       map[string]*pgxpool.Pool
	Appender    *chain.Appender
	Timeout     time.Duration // from configuration; each append has its own deadline
	Correlation func() (string, error)
}

// Payload is the AgentKeyListStateChangedPayload of record-event.v6 for c: from_state is absent for the first load; a VALID state names its digest and
// generation and no reason; an INVALID state names its reason and no digest or generation.
func Payload(c Change) (map[string]any, error) {
	p := map[string]any{"to_state": string(c.To)}
	if c.From != "" {
		p["from_state"] = string(c.From)
	}
	switch c.To {
	case StateValid:
		if c.Digest == "" || c.Generation < 1 || c.Reason != "" {
			return nil, errors.New("agentkeys: a VALID change names a digest and a positive generation, and no reason")
		}
		p["digest"], p["generation"] = c.Digest, c.Generation
	case StateInvalid:
		if c.Reason == "" || c.Reason == reasonRecordFirst || c.Digest != "" || c.Generation != 0 {
			return nil, errors.New("agentkeys: an INVALID change names a contract reason, and no digest or generation")
		}
		p["reason"] = string(c.Reason)
	default:
		return nil, errors.New("agentkeys: a change names a state")
	}
	return p, nil
}

// RecordKeyListChange implements ChangeRecorder.
func (r *RecordChanges) RecordKeyListChange(ctx context.Context, c Change) error {
	if r == nil || r.Appender == nil || r.Timeout <= 0 || r.Correlation == nil {
		return errors.New("agentkeys: the recorder needs an appender, a positive timeout and a correlation source")
	}
	pool, ok := r.Pools[c.Tenant]
	if !ok || pool == nil {
		return ErrUnknownTenant
	}
	payload, err := Payload(c)
	if err != nil {
		return err
	}
	corr, err := r.Correlation()
	if err != nil {
		return fmt.Errorf("agentkeys: a correlation id: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("agentkeys: begin: %w", err)
	}
	ev := chain.Event{TenantID: c.Tenant, CorrelationID: corr, WrittenBy: recordEmitter, Actor: recordEmitter, EventType: eventKeyListChanged,
		ObjectRef: c.Tenant, Payload: payload}
	if _, err := r.Appender.Append(ctx, tx, ev); err != nil {
		rb, stop := context.WithTimeout(context.WithoutCancel(ctx), r.Timeout)
		defer stop()
		_ = tx.Rollback(rb)
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("agentkeys: commit: %w", err)
	}
	return nil
}
