// Package store is mock_switch's state in its own PostgreSQL database: transfers and an append-only event log, read through a
// SYNTHETIC clock that only the bench control moves (REQ-ENV-012, REQ-ENV-011; Vellum Bank, SYNTHETIC). The status of a transfer
// is never stored: it is derived from the events that are visible at the clock's time, by event time, so a late, duplicate or
// out-of-order delivery shows up exactly as it would from a real rail and nothing is mocked inside the core.
package store

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// epoch is where the SYNTHETIC clock starts.
var epoch = time.Date(2026, 10, 1, 9, 40, 0, 0, time.UTC)

var statuses = map[string]bool{"PENDING": true, "SETTLED": true, "FAILED": true, "TIMED_OUT": true}

// rawCodes are the switch's own codes, labelled SYNTHETIC: what the rail would say before it is mapped to a status.
var rawCodes = map[string]string{"SETTLED": "SYN-00", "FAILED": "SYN-05", "TIMED_OUT": "SYN-91", "PENDING": "SYN-09"}
var finals = map[string]bool{"SETTLED": true, "FAILED": true}

const initialStatus = "PENDING"

// State is the read result for one transfer.
type State struct {
	Facts        map[string]any
	VersionToken string
	AsOf         string
}

// Event is one delivery of an event.
type Event struct {
	Seq            int64  `json:"delivery_seq"`
	EventID        string `json:"event_id"`
	Kind           string `json:"kind"`
	Status         string `json:"status"`
	EffectiveAt    string `json:"effective_at"`
	VisibleAt      string `json:"visible_at"`
	DestinationAck bool   `json:"destination_ack"`
}

// EventIn is what the bench control adds. VisibleAt is when a read can first see the event; EffectiveAt is when it happened.
type EventIn struct {
	Ref         string
	EventID     string
	Kind        string
	Status      string
	EffectiveAt string
	VisibleAt   string
	// DestinationAck is optional: nil is false.
	DestinationAck *bool
}

// Store is safe for concurrent use.
type Store struct{ pool *pgxpool.Pool }

// Open connects with dsn.
func Open(ctx context.Context, dsn string) (*Store, error) {
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return &Store{pool: pool}, nil
}

// Close releases the connections.
func (s *Store) Close() { s.pool.Close() }

// Migrate applies the embedded migrations once, in order.
func (s *Store) Migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // a rollback after commit is a no-op
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(24)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY)`); err != nil {
		return err
	}
	names, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, f := range names {
		var done bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE name = $1)`, f.Name()).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		body, err := migrationFiles.ReadFile("migrations/" + f.Name())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("%s: %w", f.Name(), err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (name) VALUES ($1)`, f.Name()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// switchRef is a stable id per transfer: sw_ and the part of the ref after its last dash.
func switchRef(ref string) string { return "sw_" + ref[strings.LastIndex(ref, "-")+1:] }

func ts(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Seed inserts the fixed SYNTHETIC transfers and each one's first event; it is safe to run again.
func (s *Store) Seed(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // a rollback after commit is a no-op
	if _, err := tx.Exec(ctx, `INSERT INTO clock (id, now) VALUES (1, $1) ON CONFLICT DO NOTHING`, epoch); err != nil {
		return err
	}
	for i, ref := range []string{"TX-3001", "TX-3002", "TX-3003"} {
		tag, err := tx.Exec(ctx, `INSERT INTO transfers (ref, amount_minor, currency) VALUES ($1, $2, 'NGN') ON CONFLICT DO NOTHING`, ref, int64(125000+i*50000))
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			if _, err := tx.Exec(ctx, `INSERT INTO events (event_id, ref, kind, status, effective_at, visible_at) VALUES ($1, $2, 'STATUS', $3, $4, $4)`,
				"ev-"+ref+"-0", ref, initialStatus, epoch); err != nil {
				return err
			}
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) now(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (time.Time, error) {
	var t time.Time
	err := q.QueryRow(ctx, `SELECT now FROM clock WHERE id = 1`).Scan(&t)
	return t.UTC(), err
}

// snapshot is one REPEATABLE READ, read-only transaction: a read sees one moment of the clock and the events (A894).
func (s *Store) snapshot(ctx context.Context) (pgx.Tx, error) {
	return s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

// ReadState derives the transfer's state at the clock's time from the FIRST delivery of each event ID (a redelivery changes nothing,
// A894), the latest by effective time, a tie going to the greater event ID. The version token counts the distinct events visible.
func (s *Store) ReadState(ctx context.Context, ref string) (State, bool, error) {
	tx, err := s.snapshot(ctx)
	if err != nil {
		return State{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	now, err := s.now(ctx, tx)
	if err != nil {
		return State{}, false, err
	}
	var amount *int64 // nil on a loaded transfer, as are the other pointers where the load gave nothing
	var currency, givenRef *string
	var received time.Time
	if err := tx.QueryRow(ctx, `SELECT amount_minor, currency, received_at, switch_ref FROM transfers WHERE ref = $1`, ref).Scan(&amount, &currency, &received, &givenRef); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return State{}, false, nil
		}
		return State{}, false, err
	}
	var status string
	var eff time.Time
	var n int64
	var ack bool
	var rawCode, rawLabel *string
	var final *bool
	err = tx.QueryRow(ctx, `
		WITH first_delivery AS (
			SELECT DISTINCT ON (event_id) event_id, status, effective_at, visible_at, destination_ack, raw_code, raw_code_label, final FROM events WHERE ref = $1 ORDER BY event_id, delivery_seq
		), visible AS (
			SELECT * FROM first_delivery WHERE visible_at <= $2
		)
		SELECT status, effective_at, (SELECT count(*) FROM visible), destination_ack, raw_code, raw_code_label, final FROM visible ORDER BY effective_at DESC, event_id COLLATE "C" DESC LIMIT 1`, ref, now).Scan(&status, &eff, &n, &ack, &rawCode, &rawLabel, &final)
	if err != nil {
		return State{}, false, err
	}
	facts := map[string]any{
		"status": status, "final": or(final, finals[status]), "status_effective_at": ts(eff), "switch_ref": or(givenRef, switchRef(ref)),
		"raw_code": or(rawCode, rawCodes[status]), "raw_code_label": or(rawLabel, "SYNTHETIC"), "destination_ack": ack, "received_at": ts(received),
	}
	if amount != nil && currency != nil {
		facts["amount_minor"], facts["currency"] = *amount, *currency
	}
	return State{
		Facts:        facts,
		VersionToken: "v" + strconv.FormatInt(n, 10),
		AsOf:         ts(now),
	}, true, nil
}

// Events lists the visible deliveries of a transfer in delivery order.
func (s *Store) Events(ctx context.Context, ref string) ([]Event, error) {
	tx, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	now, err := s.now(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT delivery_seq, event_id, kind, status, effective_at, visible_at, destination_ack FROM events WHERE ref = $1 AND visible_at <= $2 ORDER BY visible_at, delivery_seq`, ref, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Event{}
	for rows.Next() {
		var e Event
		var eff, vis time.Time
		if err := rows.Scan(&e.Seq, &e.EventID, &e.Kind, &e.Status, &eff, &vis, &e.DestinationAck); err != nil {
			return nil, err
		}
		e.EffectiveAt, e.VisibleAt = ts(eff), ts(vis)
		out = append(out, e)
	}
	return out, rows.Err()
}

// AddEvent appends one delivery. It refuses an unknown transfer, an unknown status, an empty event id and a time that is not RFC 3339.
func (s *Store) AddEvent(ctx context.Context, e EventIn) error {
	if e.EventID == "" || e.Kind != "STATUS" || !statuses[e.Status] {
		return errors.New("event: event_id, kind STATUS and a known status are required")
	}
	eff, err := time.Parse(time.RFC3339, e.EffectiveAt)
	if err != nil {
		return fmt.Errorf("event: effective_at: %w", err)
	}
	vis, err := time.Parse(time.RFC3339, e.VisibleAt)
	if err != nil {
		return fmt.Errorf("event: visible_at: %w", err)
	}
	ack := e.DestinationAck != nil && *e.DestinationAck
	tag, err := s.pool.Exec(ctx, `INSERT INTO events (event_id, ref, kind, status, effective_at, visible_at, destination_ack) SELECT $1, ref, $3, $4, $5, $6, $7 FROM transfers WHERE ref = $2`,
		e.EventID, e.Ref, e.Kind, e.Status, eff.UTC(), vis.UTC(), ack)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("event: no such transfer")
	}
	return nil
}

// Advance moves the SYNTHETIC clock forward and returns the new time. It is the only thing that moves it.
func (s *Store) Advance(ctx context.Context, seconds int64) (string, error) {
	if seconds < 0 {
		return "", errors.New("the clock never runs backwards")
	}
	var t time.Time
	err := s.pool.QueryRow(ctx, `UPDATE clock SET now = now + make_interval(secs => $1) WHERE id = 1 RETURNING now`, float64(seconds)).Scan(&t)
	return ts(t), err
}

// Truth is the benchmark's view: the clock and every event, visible or not (INV-22).
func (s *Store) Truth(ctx context.Context) (map[string]any, error) {
	tx, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	now, err := s.now(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT delivery_seq, event_id, ref, kind, status, effective_at, visible_at, destination_ack FROM events ORDER BY delivery_seq`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	evs := []map[string]any{}
	for rows.Next() {
		var seq int64
		var id, ref, kind, status string
		var eff, vis time.Time
		var ack bool
		if err := rows.Scan(&seq, &id, &ref, &kind, &status, &eff, &vis, &ack); err != nil {
			return nil, err
		}
		evs = append(evs, map[string]any{"delivery_seq": seq, "event_id": id, "ref": ref, "kind": kind, "status": status, "effective_at": ts(eff), "visible_at": ts(vis), "destination_ack": ack})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(evs, func(i, j int) bool { return evs[i]["delivery_seq"].(int64) < evs[j]["delivery_seq"].(int64) })
	return map[string]any{"clock": ts(now), "events": evs}, nil
}

// or is the stored value, or what the rail derives when nothing was stored.
func or[T any](stored *T, derived T) T {
	if stored != nil {
		return *stored
	}
	return derived
}
