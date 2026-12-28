// Package outage keeps what a signing outage refused and writes the one summary Record event after recovery (SEC-24; A2133, A2139, A2018; REQ-AUD-001, REQ-SEC-001, REQ-SEC-004; INV-07).
//
// An outage is a tenant's: it starts at the first piece of its work that signing refused, counts the work by class, and ends when every class that was refused has signed again. There is no
// debounce and no threshold (AGENT-16). The counts live in the table signing_outage (migration 0237), because while a signing service is down the Record cannot be signed either, so the Record is
// not where the refusals can be kept; the table survives a restart, and the summary is written from it. Settle appends SIGNING_OUTAGE_RECOVERED and records its event in the table in one
// transaction, so an outage has one event whatever the number of sweepers, a failed append leaves the outage to be settled by the next call, and a crash at any step loses nothing.
package outage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/signoutage"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	errPrefix = "outage: "

	// EventType is the Record event type of the summary (record-event.v4 minor 4.18).
	EventType = "SIGNING_OUTAGE_RECOVERED"

	pgInsufficientPrivilege = "42501"
	pgCheckViolation        = "23514"
	timestampLayout         = "2006-01-02T15:04:05.000Z"
)

var (
	// ErrConfig is returned by a Tracker that is not fully configured: it refuses to act.
	ErrConfig = errors.New(errPrefix + "the tracker needs a pool, a clock, an ID source, an appender, an emitter and a call timeout")
	// ErrTenant is returned when the tenant named is not the tenant of the Tracker's login: nothing is counted or written.
	ErrTenant = errors.New(errPrefix + "the tenant is not the one this login belongs to")
	// ErrEndBeforeStart is returned when the end of an outage would be before its start (a clock that jumped back): the outage stays open and nothing is written.
	ErrEndBeforeStart = errors.New(errPrefix + "the end of the outage would be before its start")
	// ErrCrash is what a test's Boundary returns to stop Settle at a step.
	ErrCrash = errors.New(errPrefix + "crash injected")
)

// Point is a step of Settle at which a test can stop it (the crash harness; production leaves Boundary nil).
type Point string

const (
	PointAfterNext   Point = "after_next"   // the outage is locked and read
	PointAfterAppend Point = "after_append" // the summary event is appended in the transaction
	PointAfterMark   Point = "after_mark"   // the outage row has its event, nothing is committed
	// PointAfterRecover is in Recovered, after the database took the recovery and before the process forgets the class: the place a refusal of the same class from another goroutine can land.
	PointAfterRecover Point = "after_recover"
)

// IDSource makes the prefixed ULIDs of PERD 32.3.
type IDSource interface {
	ID(prefix string) (string, error)
}

// Tracker implements signoutage.Port over the database. Its Pool must be the login of one tenant and one emitter (the database takes the tenant from the login, REQ-SEC-004); a Tracker is for that tenant
// and refuses any other.
type Tracker struct {
	Pool  *pgxpool.Pool
	Clock clock.Clock
	IDs   IDSource
	// Rec appends the summary event. It must have no Outage of its own: the summary's own signing failure is not a piece of refused work, and a Tracker reporting to itself would count its retries.
	Rec *chain.Appender
	// WrittenBy is the emitter of the Pool's login, which signs and writes the summary (the database refuses another).
	WrittenBy string
	// Timeout bounds every call the Tracker makes to the database, taken apart from the caller's context so that the refusal of work whose own context ended is still counted. It comes from configuration
	// and has no default (AGENT-16): a Tracker without one refuses to act.
	Timeout time.Duration
	// Log receives the one line of fixed text for a failure that the caller does not see (the failure of Recovered). Optional: nil logs nothing.
	Log *slog.Logger
	// Boundary is called at each step of Settle. Production leaves it nil; the crash harness returns ErrCrash.
	Boundary func(Point) error

	mu      sync.Mutex
	loaded  bool
	tenant  string                    // the tenant of the login, once the database has said so: a later call that names another is refused without a round trip
	waiting map[signoutage.Class]bool // the classes of the open outage that refused work and have not signed since, as this process knows them
	// seen counts the refusals this process made for each class. A recovery forgets a class only if no refusal of it landed between the database taking the recovery and the process forgetting it:
	// the refusal would otherwise be lost, and the outage it opened would not end until a restart.
	seen map[signoutage.Class]uint64
}

var _ signoutage.Port = (*Tracker)(nil)

func (t *Tracker) check(tenantID string) error {
	if t == nil || t.Pool == nil || t.Clock == nil || t.IDs == nil || t.Rec == nil || t.WrittenBy == "" || t.Timeout <= 0 {
		return ErrConfig
	}
	if !chain.ValidTenantID(tenantID) {
		return fmt.Errorf("%w: the tenant ID is not in the contract's form", ErrTenant)
	}
	return nil
}

func (t *Tracker) at(p Point) error {
	if t.Boundary == nil {
		return nil
	}
	return t.Boundary(p)
}

// own is the context of one call to the database: the caller's values, its cancellation set aside, the Tracker's own bound.
func (t *Tracker) own(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), t.Timeout)
}

func mapErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case pgInsufficientPrivilege:
			return fmt.Errorf("%w: %w", ErrTenant, err)
		case pgCheckViolation:
			return fmt.Errorf("%w: %w", ErrEndBeforeStart, err)
		}
	}
	return err
}

// Refused counts one piece of refused work of the class for the tenant, opening the tenant's outage when none is open (A2133). The outage's identifier is made here; the start is the clock's now.
func (t *Tracker) Refused(ctx context.Context, tenantID string, class signoutage.Class) error {
	if err := t.check(tenantID); err != nil {
		return err
	}
	if !class.Valid() {
		return fmt.Errorf("%w: %q", signoutage.ErrClass, string(class))
	}
	id, err := t.IDs.ID("sgo")
	if err != nil {
		return fmt.Errorf("%soutage ID: %w", errPrefix, err)
	}
	at := t.Clock.Now().UTC().Truncate(time.Millisecond)
	c, cancel := t.own(ctx)
	defer cancel()
	if _, err := t.Pool.Exec(c, `SELECT signing_outage_refused_t($1, $2, $3, $4)`, tenantID, id, string(class), at); err != nil {
		return fmt.Errorf("%scount: %w", errPrefix, mapErr(err))
	}
	t.mu.Lock()
	t.tenant = tenantID
	if t.waiting == nil {
		t.waiting = map[signoutage.Class]bool{}
	}
	t.waiting[class] = true
	if t.seen == nil {
		t.seen = map[signoutage.Class]uint64{}
	}
	t.seen[class]++
	t.mu.Unlock()
	return nil
}

// load reads, once, the classes the open outage still waits for, so that a process that restarted in the middle of an outage ends it.
func (t *Tracker) load(ctx context.Context, tenantID string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.loaded {
		return nil
	}
	c, cancel := t.own(ctx)
	defer cancel()
	rows, err := t.Pool.Query(c, `SELECT signing_outage_waiting_t($1)`, tenantID)
	if err != nil {
		return fmt.Errorf("%sread the open outage: %w", errPrefix, mapErr(err))
	}
	defer rows.Close()
	if t.waiting == nil {
		t.waiting = map[signoutage.Class]bool{}
	}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return fmt.Errorf("%sread the open outage: %w", errPrefix, err)
		}
		if k := signoutage.Class(s); k.Valid() {
			t.waiting[k] = true
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%sread the open outage: %w", errPrefix, mapErr(err))
	}
	t.loaded = true
	t.tenant = tenantID
	return nil
}

// Recovered says that signing of the class worked (A2133). It does nothing, without a call to the database, for a class this process does not know to be waiting; for one that is, it marks it recovered in
// the open outage, which ends when no class it refused is left waiting. A failure is logged and returned, and never fails the signing that succeeded.
func (t *Tracker) Recovered(ctx context.Context, tenantID string, class signoutage.Class) error {
	err := t.recovered(ctx, tenantID, class)
	if err != nil && t.Log != nil {
		t.Log.Error("outage: the recovery of a signing class could not be recorded", "class", string(class))
	}
	return err
}

func (t *Tracker) recovered(ctx context.Context, tenantID string, class signoutage.Class) error {
	if err := t.check(tenantID); err != nil {
		return err
	}
	if !class.Valid() {
		return fmt.Errorf("%w: %q", signoutage.ErrClass, string(class))
	}
	if err := t.load(ctx, tenantID); err != nil {
		return err
	}
	t.mu.Lock()
	known, mine := t.waiting[class], t.tenant == tenantID
	before := make(map[signoutage.Class]uint64, len(t.seen))
	for k, v := range t.seen {
		before[k] = v
	}
	t.mu.Unlock()
	if !mine {
		return fmt.Errorf("%w: this tracker's login is another tenant's", ErrTenant)
	}
	if !known {
		return nil
	}
	at := t.Clock.Now().UTC().Truncate(time.Millisecond)
	c, cancel := t.own(ctx)
	defer cancel()
	var ended bool
	if err := t.Pool.QueryRow(c, `SELECT signing_outage_recovered_t($1, $2, $3)`, tenantID, string(class), at).Scan(&ended); err != nil {
		return fmt.Errorf("%srecover: %w", errPrefix, mapErr(err))
	}
	if err := t.at(PointAfterRecover); err != nil {
		return err
	}
	t.mu.Lock()
	if t.seen[class] == before[class] {
		delete(t.waiting, class)
	}
	if ended {
		for k := range t.waiting {
			if t.seen[k] == before[k] {
				delete(t.waiting, k)
			}
		}
	}
	t.mu.Unlock()
	return nil
}

// Settle writes the summary event of each of the tenant's outages that has ended and has none, oldest first, and returns how many it wrote. Each is one transaction: the outage is locked, the event is
// appended, and the outage row takes the event's identifier; a failure of any step rolls all of it back and returns the error, and the outage is settled by the next call (A2133: not lost). A second
// caller waits on the lock and then finds the outage settled (one event for each outage).
func (t *Tracker) Settle(ctx context.Context, tenantID string) (int, error) {
	if err := t.check(tenantID); err != nil {
		return 0, err
	}
	if _, ok := ctx.Deadline(); !ok {
		return 0, errors.New(errPrefix + "the context needs a deadline")
	}
	n := 0
	for {
		wrote, err := t.settleOne(ctx, tenantID)
		if err != nil {
			return n, err
		}
		if !wrote {
			return n, nil
		}
		n++
	}
}

type row struct {
	id             string
	started, ended time.Time
	counts         [4]int64
}

func (t *Tracker) settleOne(ctx context.Context, tenantID string) (bool, error) {
	tx, err := t.Pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	committed := false
	defer func() {
		if !committed {
			c, cancel := t.own(ctx)
			defer cancel()
			_ = tx.Rollback(c)
		}
	}()
	var r row
	err = tx.QueryRow(ctx, `SELECT outage_id, started_at, ended_at, grant_issuance, record_decision_signing, receipt_signing, record_append_signing FROM signing_outage_next_t($1)`, tenantID).
		Scan(&r.id, &r.started, &r.ended, &r.counts[0], &r.counts[1], &r.counts[2], &r.counts[3])
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("%sread: %w", errPrefix, mapErr(err))
	}
	if err := t.at(PointAfterNext); err != nil {
		return false, err
	}
	started, ended := r.started.UTC().Truncate(time.Millisecond), r.ended.UTC().Truncate(time.Millisecond)
	if ended.Before(started) {
		return false, fmt.Errorf("%w: %s", ErrEndBeforeStart, r.id)
	}
	refused := map[string]any{}
	for i, k := range signoutage.Classes() {
		if r.counts[i] > 0 {
			refused[string(k)] = r.counts[i]
		}
	}
	if len(refused) == 0 {
		return false, fmt.Errorf("%sthe outage %s refused nothing, so it has no summary", errPrefix, r.id)
	}
	minor, ok := contracts.EventMinor(EventType)
	if !ok {
		return false, fmt.Errorf("%sthe contract's table has no version for %s", errPrefix, EventType)
	}
	corr, err := t.IDs.ID("corr")
	if err != nil {
		return false, fmt.Errorf("%scorrelation ID: %w", errPrefix, err)
	}
	st, err := t.Rec.Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: corr, WrittenBy: t.WrittenBy, Actor: t.WrittenBy, EventType: EventType, ObjectRef: r.id,
		SchemaVersion: minor, Payload: map[string]any{"outage_id": r.id, "started_at": started.Format(timestampLayout), "ended_at": ended.Format(timestampLayout), "refused": refused}})
	if err != nil {
		return false, fmt.Errorf("%sappend: %w", errPrefix, err)
	}
	if err := t.at(PointAfterAppend); err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `SELECT signing_outage_summarised_t($1, $2, $3)`, tenantID, r.id, st.EventID); err != nil {
		return false, fmt.Errorf("%smark: %w", errPrefix, mapErr(err))
	}
	if err := t.at(PointAfterMark); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("%scommit: %w", errPrefix, err)
	}
	committed = true
	return true, nil
}
