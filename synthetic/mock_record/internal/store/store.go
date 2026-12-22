// Package store is mock_record's state in its own PostgreSQL database: versioned records and the effects applied to them (REQ-ENV-013, REQ-CAP-007; SYNTHETIC). Every apply is one transaction: it holds a
// lock on the idempotency key and on the record, the key, slot and original are unique constraints, and the clock is a SYNTHETIC clock kept in the database.
package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// epoch is where the SYNTHETIC clock starts; every reading adds one second to the database's tick counter.
var epoch = time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)

// Effect is what the target holds after a command (contract: Effect).
type Effect struct {
	EffectRef string `json:"effect_ref"`
	Command   string `json:"command"`
	AppliedAt string `json:"applied_at"`
}

// Correction is one applied command on a subject, as read_state lists it (contract: ReadStateResponse.corrections).
type Correction struct {
	IdempotencyKey string
	Command        string
	AppliedAt      string
}

// State is the read_state result.
type State struct {
	Facts        map[string]any
	VersionToken string
	Corrections  []Correction
	AsOf         string
}

// ApplyRequest is the apply request, typed from the contract.
type ApplyRequest struct {
	TenantID        string
	Command         string
	Params          map[string]any
	IdempotencyKey  string
	ExpectedVersion string
	SlotKey         string
	Held            func(context.Context) // kit control: waits with the key's lock taken and nothing written (A994)
	FailMidway      bool                  // kit control: fail after the first write and roll everything back (A994)
	Partial         bool                  // fault apply_partial: the record's change is committed and the effect is not written (A960)
}

// ApplyResult is the apply result; the members used depend on Result.
type ApplyResult struct {
	Result         string
	Effect         *Effect
	Existing       *Effect
	Code           string
	CurrentVersion string // set for VERSION_CONFLICT
}

// FindResult is the find_effect result.
type FindResult struct {
	Result string
	Effect *Effect
	AsOf   string
}

// Store is safe for concurrent use.
type Store struct {
	pool     *pgxpool.Pool
	gate     sync.RWMutex // held to read while a dispatch commits, to write while the clock advances
	advanced int64        // seconds the bench has advanced the clock, under gate (A1031)
	flights  sync.Map     // the dispatches in flight
}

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

// Close releases the pool.
func (s *Store) Close() { s.pool.Close() }

// Migrate applies every embedded migration not yet run, in file order, under an advisory lock.
func (s *Store) Migrate(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }() // after a commit this is a no-op
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7402625)`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := migrationFiles.ReadDir("migrations")
	if err != nil {
		return err
	}
	for _, e := range entries {
		var done bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)`, e.Name()).Scan(&done); err != nil {
			return err
		}
		if done {
			continue
		}
		text, err := migrationFiles.ReadFile("migrations/" + e.Name())
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, string(text)); err != nil {
			return fmt.Errorf("migration %s: %w", e.Name(), err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (version) VALUES ($1)`, e.Name()); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// Seed inserts the synthetic records that are not there yet (idempotent).
func (s *Store) Seed(ctx context.Context) error {
	for _, r := range seedRecords() {
		b, err := json.Marshal(r.facts)
		if err != nil {
			return err
		}
		if _, err := s.pool.Exec(ctx, `INSERT INTO records (record_id, kind, facts, version) VALUES ($1, $2, $3, 1) ON CONFLICT DO NOTHING`, r.id, r.kind, b); err != nil {
			return err
		}
	}
	return nil
}

func tick(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}) (string, error) {
	var n int64
	if err := q.QueryRow(ctx, `UPDATE synthetic_clock SET ticks = ticks + 1 WHERE id = 1 RETURNING ticks`).Scan(&n); err != nil {
		return "", err
	}
	return epoch.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z"), nil
}

func token(v int) string { return fmt.Sprintf("v%d", v) }

func loadFacts(raw []byte) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// ReadState returns the subject's facts, version token, corrections and as_of, all from one snapshot; false when there is no record of that kind with that ID.
func (s *Store) ReadState(ctx context.Context, kind, subject string) (State, bool, error) {
	asOf, err := tick(ctx, s.pool) // before the snapshot: the state is at least as new as as_of
	if err != nil {
		return State{}, false, err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return State{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	var raw []byte
	var version int
	err = tx.QueryRow(ctx, `SELECT facts, version FROM records WHERE record_id = $1 AND kind = $2`, subject, kind).Scan(&raw, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, false, nil
	}
	if err != nil {
		return State{}, false, err
	}
	facts, err := loadFacts(raw)
	if err != nil {
		return State{}, false, err
	}
	rows, err := tx.Query(ctx, `SELECT idempotency_key, command, applied_at FROM effects WHERE subject = $1 ORDER BY seq`, subject)
	if err != nil {
		return State{}, false, err
	}
	defer rows.Close()
	corr := []Correction{}
	for rows.Next() {
		var c Correction
		if err := rows.Scan(&c.IdempotencyKey, &c.Command, &c.AppliedAt); err != nil {
			return State{}, false, err
		}
		corr = append(corr, c)
	}
	if err := rows.Err(); err != nil {
		return State{}, false, err
	}
	return State{Facts: facts, VersionToken: token(version), Corrections: corr, AsOf: asOf}, true, nil
}

// FindEffect answers from this service's own table. An apply holds its key's lock until it commits or rolls back, so while that lock is taken the answer is NOT_YET_KNOWN; once it is free, every
// earlier apply of the key is visible and an unknown key is absent authoritatively (INV-37). Finders share the lock, so they never hide a key from each other.
func (s *Store) FindEffect(ctx context.Context, key string) (FindResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return FindResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // releases the shared lock; nothing is written in this transaction
	var free bool
	if err := tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock_shared(hashtext($1))`, key).Scan(&free); err != nil {
		return FindResult{}, err
	}
	var e Effect
	err = tx.QueryRow(ctx, `SELECT effect_ref, command, applied_at FROM effects WHERE idempotency_key = $1`, key).Scan(&e.EffectRef, &e.Command, &e.AppliedAt)
	if err == nil {
		return FindResult{Result: "FOUND", Effect: &e}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return FindResult{}, err
	}
	if !free {
		return FindResult{Result: "NOT_YET_KNOWN"}, nil
	}
	asOf, err := tick(ctx, s.pool)
	if err != nil {
		return FindResult{}, err
	}
	return FindResult{Result: "ABSENT_AUTHORITATIVE", AsOf: asOf}, nil
}

func hashOf(r ApplyRequest) string {
	b, _ := json.Marshal([]any{r.TenantID, r.Command, r.Params, r.SlotKey}) // map keys are sorted by encoding/json; strings, bools and finite numbers never fail to marshal
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func refused(code string) ApplyResult { return ApplyResult{Result: "REFUSED", Code: code} }

// expiredOr is the answer of a dispatch that did not commit: the error, or the refusal of one past the horizon.
func expiredOr(err error) (ApplyResult, error) {
	if err != nil {
		return ApplyResult{}, err
	}
	return refused("DISPATCH_EXPIRED"), nil
}

// uniqueRefusal maps a unique violation of the effects table to its refusal code; "" for any other error.
func uniqueRefusal(err error) string {
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "23505" {
		return ""
	}
	switch pe.ConstraintName {
	case "effects_slot_key_uq":
		return "REMEDY_SLOT_TAKEN"
	case "effects_original_uq":
		return "ALREADY_CORRECTED"
	}
	return ""
}

// Apply runs one command in one transaction. The checks run in the order of the contract's results: a known key (duplicate or
// conflict), the command and subject, the slot, the version, the command's own rule, and only then the write.
func (s *Store) Apply(ctx context.Context, r ApplyRequest) (ApplyResult, error) {
	d := s.enter(ctx)
	defer s.leave(d) // deferred first, so it runs after the rollback below
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // after a commit this is a no-op
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, r.IdempotencyKey); err != nil {
		return ApplyResult{}, err
	}
	if r.Held != nil {
		r.Held(d.wait)
	}
	h := hashOf(r)
	var prior Effect
	var priorHash string
	err = tx.QueryRow(ctx, `SELECT effect_ref, command, applied_at, payload_hash FROM effects WHERE idempotency_key = $1`, r.IdempotencyKey).Scan(&prior.EffectRef, &prior.Command, &prior.AppliedAt, &priorHash)
	if err == nil {
		if priorHash == h {
			return ApplyResult{Result: "DUPLICATE", Existing: &prior}, nil
		}
		return refused("IDEMPOTENCY_CONFLICT"), nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return ApplyResult{}, err
	}
	if r.Command != RecreditCommand {
		return refused("UNKNOWN_COMMAND"), nil
	}
	subject, _ := r.Params["subject"].(string) // an absent or non-string subject is no record
	var raw []byte
	var kind string
	var version int
	err = tx.QueryRow(ctx, `SELECT kind, facts, version FROM records WHERE record_id = $1 FOR UPDATE`, subject).Scan(&kind, &raw, &version)
	if errors.Is(err, pgx.ErrNoRows) {
		return refused("SUBJECT_NOT_FOUND"), nil
	}
	if err != nil {
		return ApplyResult{}, err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM effects WHERE slot_key = $1)`, r.SlotKey).Scan(&taken); err != nil {
		return ApplyResult{}, err
	}
	if taken {
		return refused("REMEDY_SLOT_TAKEN"), nil
	}
	if r.ExpectedVersion != token(version) {
		return ApplyResult{Result: "VERSION_CONFLICT", CurrentVersion: token(version)}, nil
	}
	facts, err := loadFacts(raw)
	if err != nil {
		return ApplyResult{}, err
	}
	next, refusal := recreditRule(kind, facts, r.Params)
	if refusal != "" {
		return refused(refusal), nil
	}
	nb, err := json.Marshal(next)
	if err != nil {
		return ApplyResult{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE records SET facts = $2, version = version + 1 WHERE record_id = $1`, subject, nb); err != nil {
		return ApplyResult{}, err
	}
	if r.FailMidway {
		return ApplyResult{}, errors.New("failed part way: the deferred rollback leaves nothing") // A994
	}
	if r.Partial {
		if expired, err := s.commit(ctx, tx, d); expired || err != nil {
			return expiredOr(err)
		}
		return ApplyResult{Result: "PARTIAL"}, nil
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT nextval('effect_ref_seq')`).Scan(&n); err != nil {
		return ApplyResult{}, err
	}
	appliedAt, err := tick(ctx, tx)
	if err != nil {
		return ApplyResult{}, err
	}
	e := Effect{EffectRef: fmt.Sprintf("SYNTHETIC-recredit-%06d", n), Command: r.Command, AppliedAt: appliedAt}
	if _, err := tx.Exec(ctx, `INSERT INTO effects (idempotency_key, payload_hash, command, subject, slot_key, effect_ref, applied_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		r.IdempotencyKey, h, e.Command, subject, r.SlotKey, e.EffectRef, appliedAt); err != nil {
		if code := uniqueRefusal(err); code != "" {
			return refused(code), nil
		}
		return ApplyResult{}, err
	}
	if expired, err := s.commit(ctx, tx, d); expired || err != nil {
		return expiredOr(err)
	}
	return ApplyResult{Result: "APPLIED", Effect: &e}, nil
}

// Truth is the benchmark's view: every record and every effect, for the bench listener only (REQ-ENV-008 pattern).
type Truth struct {
	Records map[string]map[string]any `json:"records"`
	Effects []map[string]any          `json:"effects"`
}

// Truth reads everything in one snapshot.
func (s *Store) Truth(ctx context.Context) (Truth, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return Truth{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	t := Truth{Records: map[string]map[string]any{}, Effects: []map[string]any{}}
	rows, err := tx.Query(ctx, `SELECT record_id, facts, version FROM records ORDER BY record_id`)
	if err != nil {
		return Truth{}, err
	}
	for rows.Next() {
		var id string
		var raw []byte
		var v int
		if err := rows.Scan(&id, &raw, &v); err != nil {
			rows.Close()
			return Truth{}, err
		}
		f, err := loadFacts(raw)
		if err != nil {
			rows.Close()
			return Truth{}, err
		}
		f["_version"] = token(v)
		t.Records[id] = f
	}
	rows.Close()
	rows, err = tx.Query(ctx, `SELECT effect_ref, command, idempotency_key, subject, slot_key FROM effects ORDER BY seq`)
	if err != nil {
		return Truth{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var a, b, c, d, e string
		if err := rows.Scan(&a, &b, &c, &d, &e); err != nil {
			return Truth{}, err
		}
		t.Effects = append(t.Effects, map[string]any{"effect_ref": a, "command": b, "idempotency_key": c, "subject": d, "slot_key": e})
	}
	return t, rows.Err()
}

// OutsideWrite is the fault outside_writer: a second writer edits the record directly, so its version moves and no effect of this service explains it. It reports whether the record exists.
func (s *Store) OutsideWrite(ctx context.Context, subject string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE records SET facts = facts || '{"outside_edit": true}'::jsonb, version = version + 1 WHERE record_id = $1`, subject)
	return tag.RowsAffected() == 1, err
}

// SubjectOf is the record an effect of the key was applied to, or "" when the key has none.
func (s *Store) SubjectOf(ctx context.Context, key string) (string, error) {
	var subject string
	err := s.pool.QueryRow(ctx, `SELECT subject FROM effects WHERE idempotency_key = $1`, key).Scan(&subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return subject, err
}

// NewBundle adds a fresh SYNTHETIC bundle whose provisioning failed, for the qualification kit (A994).
func (s *Store) NewBundle(ctx context.Context, id string) error {
	facts, err := json.Marshal(bundle("FAILED", 150000))
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO records (record_id, kind, facts, version) VALUES ($1, 'bundle', $2, 1)`, id, facts)
	return err
}
