package store

// IL's load route (A927, A1043): the bench replaces every transfer with the ones given. It is made before a case runs, not during one: TRUNCATE is not safe for a read in progress,
// and it is how the append-only event log is cleared (its trigger refuses a delete). SYNTHETIC.

import (
	"context"
	"time"
)

// Loaded is one transfer as a load gives it.
type Loaded struct {
	Status                           string
	Final                            bool
	SwitchRef, RawCode, RawCodeLabel string
	DestinationAck                   bool
	ReceivedAt                       time.Time
}

// KnownStatus reports whether the switch has that status word.
func KnownStatus(status string) bool { return statuses[status] }

// Load replaces every transfer and event with the transfers given, in one transaction. Each has one event, visible at once.
func (s *Store) Load(ctx context.Context, records map[string]Loaded) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // a rollback after commit is a no-op
	if _, err := tx.Exec(ctx, `TRUNCATE events, transfers`); err != nil {
		return err
	}
	now, err := s.now(ctx, tx)
	if err != nil {
		return err
	}
	for ref, r := range records {
		if _, err := tx.Exec(ctx, `INSERT INTO transfers (ref, received_at, switch_ref) VALUES ($1, $2, $3)`, ref, r.ReceivedAt, r.SwitchRef); err != nil {
			return err
		}
		visible := r.ReceivedAt
		if visible.After(now) {
			visible = now
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events (event_id, ref, kind, status, effective_at, visible_at, destination_ack, raw_code, raw_code_label, final) VALUES ($1, $2, 'STATUS', $3, $4, $5, $6, $7, $8, $9)`,
			"ev-"+ref+"-0", ref, r.Status, r.ReceivedAt, visible, r.DestinationAck, r.RawCode, r.RawCodeLabel, r.Final); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
