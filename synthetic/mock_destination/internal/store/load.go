package store

// IL's load route (A927, A1043): the bench replaces every transfer with the ones given. It is made before a case runs, not during one: TRUNCATE is not safe for a read in progress,
// and it is how the append-only event log is cleared (its trigger refuses a delete). SYNTHETIC.

import (
	"context"
	"time"
)

// Loaded is one transfer as a load gives it.
type Loaded struct {
	Status          string
	SettlementState string
	EffectiveAt     time.Time
}

// StatusOfCredit gives the event status whose credit_state is the one given.
func StatusOfCredit(credit string) (string, bool) {
	for status, state := range creditStates {
		if state == credit {
			return status, true
		}
	}
	return "", false
}

// KnownSettlement reports whether the destination has that settlement state.
func KnownSettlement(state string) bool { return settlementStates[state] }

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
		if _, err := tx.Exec(ctx, `INSERT INTO transfers (ref) VALUES ($1)`, ref); err != nil {
			return err
		}
		visible := r.EffectiveAt
		if visible.After(now) {
			visible = now
		}
		if _, err := tx.Exec(ctx, `INSERT INTO events (event_id, ref, kind, status, effective_at, visible_at, settlement_state) VALUES ($1, $2, 'STATUS', $3, $4, $5, $6)`,
			"ev-"+ref+"-0", ref, r.Status, r.EffectiveAt, visible, r.SettlementState); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
