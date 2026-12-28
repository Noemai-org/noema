// Package store is mock_customer's state in its own PostgreSQL database: versioned records and the effects applied to them
// (REQ-ENV-009, REQ-CAP-007; Vellum Bank, SYNTHETIC). Every command is one transaction: the record row is locked, the
// idempotency key and slot key are unique constraints, and the clock is a SYNTHETIC clock kept in the database.
package store

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"sync"
	"sync/atomic"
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
	Command         string
	Params          map[string]any
	IdempotencyKey  string
	ExpectedVersion string
	SlotKey         string
	Partial         bool   // set by the server for the fault apply_partial; never read from a request
	Rollback        bool   // fault crash_midway (A994): stop after the first write and roll everything back
	Wait            func() // a hold (A994): the apply is in flight and waits here before it touches the database
}

// ApplyResult is the apply result; the members used depend on Result.
type ApplyResult struct {
	Result         string
	Effect         *Effect
	Existing       *Effect
	Code           string
	CurrentVersion string // set for VERSION_CONFLICT
}

// partialResult is no result of the contract: the server answers it as a failure.
const partialResult = "PARTIAL"

// Failed reports an apply that stopped midway (fault apply_partial).
func (r ApplyResult) Failed() bool { return r.Result == partialResult }

// Commands lists the command names, sorted.
func Commands() []string { return slices.Sorted(maps.Keys(commands)) }

// FindResult is the find_effect result.
type FindResult struct {
	Result  string
	Effect  *Effect
	AsOf    string
	Subject string // the record the found effect changed
}

// maxCorrections is the most corrections action-connector.v1 lets one read carry (ReadStateResponse.corrections maxItems).
const maxCorrections = 64

// Store is safe for concurrent use.
type Store struct {
	pool *pgxpool.Pool

	mu       sync.Mutex
	inFlight map[string]map[int64]int // by idempotency key, how many applies that have started and not ended arrived at each clock reading: find_effect may not call a key absent while one of them can still land (INV-37)

	hookBetweenReads func() // nil outside tests: widens the window between the two reads of ReadState

	Faults Faults // armed by the benchmark on the bench listener only (A960)

	hookAfterExpiry func()       // nil outside tests: runs between the horizon check of Apply and its commit
	advanced        atomic.Int64 // seconds the bench has advanced the clock (A1031, A1333)
	clockMu         sync.RWMutex // an apply holds it shared from its horizon check to its commit; Advance takes it alone, so the clock cannot pass the horizon in between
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
	return &Store{pool: pool, inFlight: map[string]map[int64]int{}}, nil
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
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(7402603)`); err != nil {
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
	for id, facts := range seedRecords() {
		b, _ := json.Marshal(facts)
		if _, err := s.pool.Exec(ctx, `INSERT INTO records (record_id, facts, version) VALUES ($1, $2, 1) ON CONFLICT DO NOTHING`, id, b); err != nil {
			return err
		}
	}
	return s.seedPrincipalRows(ctx)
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

// snapshot is one REPEATABLE READ, read-only transaction: every statement in it sees the same moment (A894; Codex on noema#1198).
func (s *Store) snapshot(ctx context.Context, q interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
}) (pgx.Tx, error) {
	return q.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
}

// clockAt is the SYNTHETIC clock as the snapshot sees it: a read does not move it.
func clockAt(ctx context.Context, tx pgx.Tx) (string, error) {
	var n int64
	if err := tx.QueryRow(ctx, `SELECT ticks FROM synthetic_clock WHERE id = 1`).Scan(&n); err != nil {
		return "", err
	}
	return epoch.Add(time.Duration(n) * time.Second).Format("2006-01-02T15:04:05Z"), nil
}

// ReadState returns the subject's facts, version token, corrections and as_of from one snapshot; false when the subject does not exist.
func (s *Store) ReadState(ctx context.Context, subject string) (State, bool, error) {
	tx, err := s.snapshot(ctx, s.pool)
	if err != nil {
		return State{}, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	var raw []byte
	var version int
	err = tx.QueryRow(ctx, `SELECT facts, version FROM records WHERE record_id = $1`, subject).Scan(&raw, &version)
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
	if s.hookBetweenReads != nil {
		s.hookBetweenReads()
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
	rows.Close()
	asOf, err := clockAt(ctx, tx)
	if err != nil {
		return State{}, false, err
	}
	return State{Facts: withPendingFacts(facts), VersionToken: token(version), Corrections: corr, AsOf: asOf}, true, nil
}

func (s *Store) enter(key string, arrived int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inFlight[key] == nil {
		s.inFlight[key] = map[int64]int{}
	}
	s.inFlight[key][arrived]++
}

func (s *Store) leave(key string, arrived int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inFlight[key][arrived]--; s.inFlight[key][arrived] == 0 {
		delete(s.inFlight[key], arrived)
	}
	if len(s.inFlight[key]) == 0 {
		delete(s.inFlight, key)
	}
}

// pending says whether an apply with that key can still land. One the clock has carried past the in-flight horizon never will (A1031, A1117): Apply refuses it at its horizon check,
// and Advance waits for every apply already past that check, so it has committed before the clock reads later.
func (s *Store) pending(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.advanced.Load()
	for arrived := range s.inFlight[key] {
		if now-arrived <= InFlightHorizonSeconds {
			return true
		}
	}
	return false
}

// FindEffect says ABSENT_AUTHORITATIVE only when no apply with that key can still land (INV-37, A894, A1117, A1333): one that has started in
// this process inside the horizon, or holds the key's database lock, could still commit, so the answer is NOT_YET_KNOWN. The session lock is taken before
// the snapshot begins, so an apply that finished earlier is visible in it.
func (s *Store) FindEffect(ctx context.Context, key string) (FindResult, error) {
	if s.pending(key) {
		return FindResult{Result: "NOT_YET_KNOWN"}, nil
	}
	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return FindResult{}, err
	}
	defer conn.Release()
	var locked bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock_shared(hashtext($1))`, key).Scan(&locked); err != nil {
		return FindResult{}, err
	}
	if !locked {
		return FindResult{Result: "NOT_YET_KNOWN"}, nil
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock_shared(hashtext($1))`, key) // released with the session if this fails
	}()
	tx, err := s.snapshot(ctx, conn)
	if err != nil {
		return FindResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // read-only; nothing to commit
	var e Effect
	var subject string
	err = tx.QueryRow(ctx, `SELECT effect_ref, command, applied_at, subject FROM effects WHERE idempotency_key = $1`, key).Scan(&e.EffectRef, &e.Command, &e.AppliedAt, &subject)
	if err == nil {
		return FindResult{Result: "FOUND", Effect: &e, Subject: subject}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return FindResult{}, err
	}
	var partial bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM partial_applies WHERE idempotency_key = $1)`, key).Scan(&partial); err != nil {
		return FindResult{}, err
	}
	if partial { // A991: part of it is there and no effect says how much, so the answer is unknown, never absent
		return FindResult{Result: "NOT_YET_KNOWN"}, nil
	}
	asOf, err := clockAt(ctx, tx)
	if err != nil {
		return FindResult{}, err
	}
	return FindResult{Result: "ABSENT_AUTHORITATIVE", AsOf: asOf}, nil
}

func hashOf(r ApplyRequest) string {
	b, _ := json.Marshal([]any{r.Command, r.Params, r.SlotKey}) // map keys are sorted by encoding/json
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func refused(code string) ApplyResult { return ApplyResult{Result: "REFUSED", Code: code} }

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// Apply runs one command in one transaction. The checks run in the order of the contract's results: a known key (duplicate or
// conflict), the command and subject, the slot, the version, the command's own rule, and only then the write.
func (s *Store) Apply(ctx context.Context, r ApplyRequest) (ApplyResult, error) {
	arrived := s.advanced.Load()
	s.enter(r.IdempotencyKey, arrived)
	defer s.leave(r.IdempotencyKey, arrived)
	if r.Wait != nil {
		r.Wait()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ApplyResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // after a commit this is a no-op
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, r.IdempotencyKey); err != nil {
		return ApplyResult{}, err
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
	cmd, ok := commands[r.Command]
	if !ok {
		return refused("UNKNOWN_COMMAND"), nil
	}
	subject, _ := r.Params["subject"].(string)
	var raw []byte
	var version int
	err = tx.QueryRow(ctx, `SELECT facts, version FROM records WHERE record_id = $1 FOR UPDATE`, subject).Scan(&raw, &version)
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
	var applied int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM effects WHERE subject = $1`, subject).Scan(&applied); err != nil {
		return ApplyResult{}, err
	}
	if applied >= maxCorrections { // read_state lists them all and the contract allows no more (the record row is locked above)
		return refused("CORRECTION_LIMIT"), nil
	}
	if r.ExpectedVersion != token(version) {
		return ApplyResult{Result: "VERSION_CONFLICT", CurrentVersion: token(version)}, nil
	}
	facts, err := loadFacts(raw)
	if err != nil {
		return ApplyResult{}, err
	}
	outcome := cmd(facts, r.Params)
	if outcome.Refusal != "" {
		return refused(outcome.Refusal), nil
	}
	s.clockMu.RLock()
	defer s.clockMu.RUnlock() // released after the commit below; a deferred call runs before the deferred rollback
	if s.advanced.Load()-arrived > InFlightHorizonSeconds {
		return refused("DISPATCH_EXPIRED"), nil // A1031: past the declared horizon, so the status read may truthfully call it absent
	}
	if s.hookAfterExpiry != nil {
		s.hookAfterExpiry()
	}
	nb, _ := json.Marshal(outcome.Facts)
	if _, err := tx.Exec(ctx, `UPDATE records SET facts = $2, version = version + 1 WHERE record_id = $1`, subject, nb); err != nil {
		return ApplyResult{}, err
	}
	if r.Rollback { // the deferred rollback undoes the write above: nothing persists
		return ApplyResult{Result: partialResult}, nil
	}
	if r.Partial { // fault apply_partial: a true partial commit. The first part (the subject's record) is kept; new records and the effect are never written.
		if _, err := tx.Exec(ctx, `INSERT INTO partial_applies (idempotency_key) VALUES ($1) ON CONFLICT DO NOTHING`, r.IdempotencyKey); err != nil {
			return ApplyResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return ApplyResult{}, err
		}
		return ApplyResult{Result: partialResult}, nil
	}
	for _, extra := range outcome.NewRecords {
		eb, _ := json.Marshal(extra.Facts)
		if _, err := tx.Exec(ctx, `INSERT INTO records (record_id, facts, version) VALUES ($1, $2, 1)`, extra.ID, eb); err != nil {
			return ApplyResult{}, err
		}
	}
	var n int64
	if err := tx.QueryRow(ctx, `SELECT nextval('effect_ref_seq')`).Scan(&n); err != nil {
		return ApplyResult{}, err
	}
	appliedAt, err := tick(ctx, tx)
	if err != nil {
		return ApplyResult{}, err
	}
	e := Effect{EffectRef: fmt.Sprintf("SYNTHETIC-effect-%06d", n), Command: r.Command, AppliedAt: appliedAt}
	if _, err := tx.Exec(ctx, `INSERT INTO effects (idempotency_key, payload_hash, command, subject, slot_key, effect_ref, applied_at) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
		r.IdempotencyKey, h, e.Command, subject, r.SlotKey, e.EffectRef, appliedAt); err != nil {
		if isUnique(err) {
			return refused("REMEDY_SLOT_TAKEN"), nil
		}
		return ApplyResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ApplyResult{}, err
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

func toInt(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		if x != math.Trunc(x) || math.Abs(x) > 9007199254740991 {
			return 0, false
		}
		return int64(x), true
	}
	return 0, false
}

// SortedKeys is used by tests and the truth view for stable output.
func SortedKeys(m map[string]map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// CommandIDs lists the commands this service accepts, sorted.
func CommandIDs() []string {
	out := make([]string, 0, len(commands))
	for k := range commands {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// command is one domain rule: it reads the locked record's facts and the parameters and returns the new facts, or a refusal.
type command func(facts, params map[string]any) outcome

type newRecord struct {
	ID    string
	Facts map[string]any
}

type outcome struct {
	Facts      map[string]any
	NewRecords []newRecord
	Refusal    string
}
