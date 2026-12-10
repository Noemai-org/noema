package postremedy

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// fixedClock is the instant one call read from the injected clock, pinned into every event the call writes: the event, its payload and the checks against the window then agree.
type fixedClock time.Time

func (f fixedClock) Now() time.Time { return time.Time(f) }

// ready checks the wiring and the deadline before anything is read or written (fail closed).
func (w *Writer) ready(ctx context.Context) error {
	if _, ok := ctx.Deadline(); !ok {
		return fmt.Errorf("%w: the context needs a deadline", ErrConfig)
	}
	if w.Pool == nil || w.Reader == nil || w.Rec == nil || w.Clock == nil || w.IDs == nil || w.RollbackTimeout <= 0 {
		return fmt.Errorf("%w: the pool, the reader, the appender, the clock, the id source and a positive rollback timeout are all required", ErrConfig)
	}
	return nil
}

// now reads the injected clock once, to the millisecond the Record's own instants have.
func (w *Writer) now() time.Time { return w.Clock.Now().UTC().Truncate(time.Millisecond) }

// pinned is the appender with this call's instant: a copy, so the writer's own appender is not changed.
func (w *Writer) pinned(now time.Time) *chain.Appender {
	a := *w.Rec
	a.Clock = fixedClock(now)
	return &a
}

// append writes one of the three events as core-outcome in the caller's transaction. A refusal is ErrRecord: the caller rolls back and nothing else was written.
func (w *Writer) append(ctx context.Context, tx pgx.Tx, now time.Time, tenantID, correlationID, eventType, objectRef string, payload any) (string, error) {
	st, err := w.pinned(now).Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: Emitter, Actor: Emitter, EventType: eventType, ObjectRef: objectRef,
		SchemaVersion: SchemaVersion, Payload: payload})
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrRecord, eventType, err)
	}
	return st.EventID, nil
}

// rollback rolls the transaction back on a context detached from the caller's cancellation but with a deadline of its own, so that a stalled database cannot hold the connection.
func (w *Writer) rollback(ctx context.Context, tx pgx.Tx) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), w.RollbackTimeout)
	defer cancel()
	if err := tx.Rollback(rctx); err != nil {
		return fmt.Errorf("%srollback: %w", errPrefix, err)
	}
	return nil
}

// fail rolls back and returns the error with any rollback failure joined, so neither is lost.
func (w *Writer) fail(ctx context.Context, tx pgx.Tx, err error) error {
	return errors.Join(err, w.rollback(ctx, tx))
}

// instants are the opening and the end of a watch, to the millisecond.
type instants struct{ opens, closes time.Time }

// maxSeconds is the largest number of seconds a Duration holds.
const maxSeconds = math.MaxInt64 / int64(time.Second)

// validate checks an open request before anything is read or written. The window is checked last and apart: it is pack data and its absence is its own fault.
func (r OpenRequest) validate() (instants, error) {
	var problem string
	switch {
	case !tenantRe.MatchString(r.TenantID):
		problem = "the tenant"
	case !correlationRe.MatchString(r.CorrelationID):
		problem = "the correlation"
	case !decisionRe.MatchString(r.DecisionID):
		problem = "the decision"
	case !slotKeyRe.MatchString(r.SlotKey):
		problem = "the slot key"
	case r.SlotEpoch < 1 || r.SlotEpoch > math.MaxInt32:
		problem = "the slot epoch"
	case !grantRe.MatchString(r.GrantID):
		problem = "the grant"
	case r.OpensAt.IsZero():
		problem = "the opening instant"
	}
	if problem != "" {
		return instants{}, fmt.Errorf("%w: %s", ErrRequest, problem)
	}
	if r.WindowSeconds == nil || *r.WindowSeconds < 1 {
		return instants{}, ErrNoWindow
	}
	if *r.WindowSeconds > maxSeconds {
		return instants{}, fmt.Errorf("%w: the window", ErrRequest)
	}
	opens := r.OpensAt.UTC().Truncate(time.Millisecond)
	return instants{opens: opens, closes: opens.Add(time.Duration(*r.WindowSeconds) * time.Second)}, nil
}

// OpenWatch opens the watch of one remedy: in one transaction on Outcome's own login it appends POST_REMEDY_WATCH_OPENED and then calls post_remedy_watch_open, which binds the row to that event. In order:
//
//  1. the request is well formed and the window is present (ErrRequest, ErrNoWindow): no default exists for it;
//  2. the Record holds no watch of the decision yet: if it holds one, the same watch is a replay and writes nothing, another one is ErrConflict;
//  3. the event and the row are written, the event first. A refused append is ErrRecord; a refusal of the slot (the key and epoch exist, were dispatched and are held by this decision and grant) is
//     ErrRefused. Either leaves no event and no row.
//
// A result is returned only when what it says is on the Record; any error returns an empty result.
func (w *Writer) OpenWatch(ctx context.Context, r OpenRequest) (OpenResult, error) {
	if err := w.ready(ctx); err != nil {
		return OpenResult{}, err
	}
	in, err := r.validate()
	if err != nil {
		return OpenResult{}, err
	}
	if res, ok, err := w.openedAlready(ctx, r, in); err != nil || ok {
		return res, err
	}
	tx, err := w.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return OpenResult{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	res, err := w.openIn(ctx, tx, r, in)
	if err != nil {
		err = w.fail(ctx, tx, err)
		if isDecisionKey(err) {
			// another delivery of the same open committed first: what it wrote is the watch, and ours left nothing
			if res, ok, rerr := w.openedAlready(ctx, r, in); rerr != nil || ok {
				return res, rerr
			}
		}
		return OpenResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return OpenResult{}, fmt.Errorf("%scommit watch %s: %w", errPrefix, res.WatchID, err)
	}
	return res, nil
}

// openIn writes the event and the row in the caller's transaction, in that order.
func (w *Writer) openIn(ctx context.Context, tx pgx.Tx, r OpenRequest, in instants) (OpenResult, error) {
	id, err := w.IDs.ID("prw")
	if err != nil {
		return OpenResult{}, fmt.Errorf("%sthe watch id: %w", errPrefix, err)
	}
	payload := contracts.RecordEventV4PostRemedyWatchOpenedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(id), DecisionId: contracts.CommonV1DecisionId(r.DecisionID),
		SlotKey: contracts.CommonV2SlotKey(r.SlotKey), GrantId: contracts.CommonV1GrantId(r.GrantID), OpensAt: contracts.CommonV1Timestamp(in.opens.Format(timestampLayout)),
		ClosesAt: contracts.CommonV1Timestamp(in.closes.Format(timestampLayout))}
	eventID, err := w.append(ctx, tx, w.now(), r.TenantID, r.CorrelationID, EventWatchOpened, id, payload)
	if err != nil {
		return OpenResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT post_remedy_watch_open($1, $2, $3, $4, $5, $6, $7, $8)`,
		id, r.DecisionID, r.SlotKey, int32(r.SlotEpoch), r.GrantID, in.opens, in.closes, eventID); err != nil {
		return OpenResult{}, refusal(err)
	}
	return OpenResult{WatchID: id, EventID: eventID, OpensAt: in.opens, ClosesAt: in.closes}, nil
}

// openedAlready answers a request whose decision has a watch on the verified Record: the same watch is returned as a replay, another one is ErrConflict. ok is false when the Record holds none.
func (w *Writer) openedAlready(ctx context.Context, r OpenRequest, in instants) (OpenResult, bool, error) {
	rows, err := w.verifiedRows(ctx, r.TenantID)
	if err != nil {
		return OpenResult{}, false, err
	}
	id, found, err := openedFor(rows, r.TenantID, r.DecisionID)
	if err != nil {
		return OpenResult{}, false, errors.Join(ErrUnreadableRecord, err)
	}
	if !found {
		return OpenResult{}, false, nil
	}
	row, ok, err := w.readWatch(ctx, id)
	if err != nil {
		return OpenResult{}, false, err
	}
	if !ok {
		return OpenResult{}, false, fmt.Errorf("%w: the Record holds the watch %s and the table does not", ErrUnreadableRecord, id)
	}
	if row.SlotKey != r.SlotKey || int64(row.SlotEpoch) != r.SlotEpoch || row.GrantID != r.GrantID || !row.OpensAt.Equal(in.opens) || !row.ClosesAt.Equal(in.closes) {
		return OpenResult{}, false, fmt.Errorf("%w: watch %s", ErrConflict, id)
	}
	return OpenResult{WatchID: id, EventID: row.OpenedEventID, OpensAt: row.OpensAt, ClosesAt: row.ClosesAt, Replayed: true}, true, nil
}

// watchRow is a watch as post_remedy_watch_read returns it.
type watchRow struct {
	WatchID, DecisionID, SlotKey, GrantID, State, OpenedEventID string
	SlotEpoch                                                   int32
	OpensAt, ClosesAt                                           time.Time
	Result, IncidentID, ClosedEventID                           *string
	ClosedAt                                                    *time.Time
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// readWatch reads one watch of the calling login's tenant through the database function; ok is false when there is none.
func (w *Writer) readWatch(ctx context.Context, id string) (watchRow, bool, error) {
	return readWatchFrom(ctx, w.Pool, id)
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func readWatchFrom(ctx context.Context, q queryRower, id string) (watchRow, bool, error) {
	var r watchRow
	err := q.QueryRow(ctx, `SELECT post_remedy_watch_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, result, closed_at, incident_id, opened_event_id, closed_event_id
		FROM post_remedy_watch_read($1)`, id).
		Scan(&r.WatchID, &r.DecisionID, &r.SlotKey, &r.SlotEpoch, &r.GrantID, &r.OpensAt, &r.ClosesAt, &r.State, &r.Result, &r.ClosedAt, &r.IncidentID, &r.OpenedEventID, &r.ClosedEventID)
	if errors.Is(err, pgx.ErrNoRows) {
		return watchRow{}, false, nil
	}
	if err != nil {
		return watchRow{}, false, refusal(err)
	}
	r.OpensAt, r.ClosesAt = r.OpensAt.UTC(), r.ClosesAt.UTC()
	return r, true, nil
}

var _ queryRower = (*pgxpool.Pool)(nil)
