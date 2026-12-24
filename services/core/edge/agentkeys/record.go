package agentkeys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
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

// digestRe is the shape of a list digest: what crypto.Hash returns.
var digestRe = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// LastRecorded finds a tenant's recorded VALID state in its chain rows (record_read_chain_t's projection, in chain order): the payload, of the highest generation,
// of the AGENT_KEY_LIST_STATE_CHANGED events that core-edge wrote about the tenant with to_state VALID (A1674; SR on noema#1584: the highest, not the last, so a
// chain that is not monotonic never lowers the floor). Two such events of one generation that name different digests are an error. found is false when the Record holds none (the first start). A
// VALID event whose payload does not name a positive generation and a digest is an error: the composition does not start on a Record it cannot read.
func LastRecorded(tenant string, rows []chain.Row) (rec Recorded, found bool, err error) {
	for _, row := range rows {
		if row.EventType != eventKeyListChanged || row.WrittenBy != recordEmitter || row.ObjectRef != tenant {
			continue
		}
		if row.Payload == nil {
			return Recorded{}, false, errors.New("agentkeys: a recorded key-list change has no payload")
		}
		var p struct {
			To         State  `json:"to_state"`
			Digest     string `json:"digest"`
			Generation int64  `json:"generation"`
		}
		if err := json.Unmarshal([]byte(*row.Payload), &p); err != nil {
			return Recorded{}, false, fmt.Errorf("agentkeys: a recorded key-list change: %w", err)
		}
		if p.To != StateValid {
			continue
		}
		if p.Generation < 1 || !digestRe.MatchString(p.Digest) {
			return Recorded{}, false, errors.New("agentkeys: a recorded VALID key-list change names no generation or digest")
		}
		switch {
		case found && p.Generation == rec.Generation && p.Digest != rec.Digest:
			return Recorded{}, false, errors.New("agentkeys: the Record names two digests for one key-list generation")
		case !found || p.Generation > rec.Generation:
			rec, found = Recorded{Generation: p.Generation, Digest: p.Digest}, true
		}
	}
	return rec, found, nil
}

// SeedFromRecord reads the tenant's chain through q (a login of that tenant holding record_read: the database takes the tenant from the login) and seeds the
// Reloader with the last VALID state it holds, before the first check (A1674). A Record with no such event seeds nothing.
func (r *Reloader) SeedFromRecord(ctx context.Context, tenant string, q chain.Queryer) error {
	rows, err := chain.ReadChain(ctx, q)
	if err != nil {
		return fmt.Errorf("agentkeys: read the Record: %w", err)
	}
	return r.SeedFromRows(tenant, rows)
}

// SeedFromRows seeds the Reloader from the tenant's chain rows already read: the last VALID state they hold, or nothing when they hold none.
func (r *Reloader) SeedFromRows(tenant string, rows []chain.Row) error {
	rec, found, err := LastRecorded(tenant, rows)
	if err != nil || !found {
		return err
	}
	return r.Seed(tenant, rec)
}
