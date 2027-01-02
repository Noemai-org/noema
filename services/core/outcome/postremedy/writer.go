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

// appendEvent writes one of the four events as core-outcome in the caller's transaction, at the schema version the contract's table gives its type (A1136): the type is looked up when the event is
// written and no version stands in the code. A type the table does not list is refused (ErrConfig) before anything is appended. A refused append is ErrRecord: the caller rolls back and nothing else was
// written. It returns the event's id and the payload hash the chain row carries.
func (w *Writer) appendEvent(ctx context.Context, tx pgx.Tx, now time.Time, tenantID, correlationID, eventType, objectRef string, payload any) (string, string, error) {
	version, listed := contracts.EventMinor(eventType)
	if !listed {
		return "", "", fmt.Errorf("%w: the contract's table lists no version for %s", ErrConfig, eventType)
	}
	hash, _, err := chain.PayloadHash(payload)
	if err != nil {
		return "", "", fmt.Errorf("%w: %s: %w", ErrRecord, eventType, err)
	}
	st, err := w.pinned(now).Append(ctx, tx, chain.Event{TenantID: tenantID, CorrelationID: correlationID, WrittenBy: Emitter, Actor: Emitter, EventType: eventType, ObjectRef: objectRef,
		SchemaVersion: version, Payload: payload})
	if err != nil {
		return "", "", fmt.Errorf("%w: %s: %w", ErrRecord, eventType, err)
	}
	return st.EventID, hash, nil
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

// maxMillis is the largest number of milliseconds a Duration holds, and so the largest window the database's `window_ms` can be given and the writer can add to an instant.
const maxMillis = math.MaxInt64 / int64(time.Millisecond)

// validate checks an open request before anything is read or written. The window is checked after the members and apart: it is pack data and its absence is its own fault, and so is the absence of
// the first read. now is the writer's clock for this call: a first read cannot be as of a later instant.
func (r OpenRequest) validate(now time.Time) (instants, error) {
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
	case r.FirstRead != nil:
		problem = r.FirstRead.problem(now)
	}
	if problem != "" {
		return instants{}, fmt.Errorf("%w: %s", ErrRequest, problem)
	}
	if r.WindowMS == nil || *r.WindowMS < 1 {
		return instants{}, ErrNoWindow
	}
	if *r.WindowMS > maxMillis {
		return instants{}, fmt.Errorf("%w: the window", ErrRequest)
	}
	if r.FirstRead == nil {
		return instants{}, ErrNoFirstRead
	}
	opens := now.UTC().Truncate(time.Millisecond) // the instant of the opening event: the appender stamps its events with this clock, to the millisecond (A1182)
	return instants{opens: opens, closes: opens.Add(time.Duration(*r.WindowMS) * time.Millisecond)}, nil
}

// problem names the first member of the first read that is missing or malformed, or is empty when it is well formed. A found original carries the effect it realised and any other answer carries none.
func (f FirstRead) problem(now time.Time) string {
	switch {
	case !correlationRe.MatchString(f.CorrelationID):
		return "the first read's correlation"
	case f.Answer != AnswerFound && f.Answer != AnswerAbsentAuthoritative && f.Answer != AnswerNotYetKnown:
		return "the first read's answer"
	case !packIDRe.MatchString(f.Capability):
		return "the first read's capability"
	case !resourceRefRe.MatchString(f.TargetRef):
		return "the first read's target"
	case f.AsOf.IsZero() || f.AsOf.UTC().Truncate(time.Millisecond).After(now):
		return "the first read's instant"
	case f.InFlightHorizonSeconds == nil || *f.InFlightHorizonSeconds < 0:
		return "the first read's in-flight horizon"
	case f.Answer == AnswerFound && (!unitRe.MatchString(f.Unit) || !magnitudeInRange(f.Magnitude)):
		return "the first read's effect"
	case f.Answer != AnswerFound && (f.Unit != "" || f.Magnitude != 0):
		return "the first read's effect (only a found original has one)"
	}
	return ""
}

// OpenWatch opens the watch of one remedy in a transaction of its own (OpenIn in the caller's transaction is the form Outcome's stores use). In order:
//
//  1. the request is well formed, the window is present and the first read of the original is present (ErrRequest, ErrNoWindow, ErrNoFirstRead): no default exists for either;
//  2. the Record holds no watch of the decision yet: if it holds one, the same watch is a replay and writes nothing, another one is ErrConflict;
//  3. the events and the row are written, each event first: POST_REMEDY_WATCH_OPENED and post_remedy_watch_open, then the first read of the original; and when that read found the original, INCIDENT_OPENED
//     and the close with LATE_SUCCESS, all in this one transaction (A1147). A refused append is ErrRecord; a refusal of the slot (the key and epoch exist, were dispatched and are held by this
//     decision and grant) is ErrRefused. Either leaves no event and no row.
//
// A result is returned only when what it says is on the Record; any error returns an empty result.
func (w *Writer) OpenWatch(ctx context.Context, r OpenRequest) (OpenResult, error) {
	if err := w.ready(ctx); err != nil {
		return OpenResult{}, err
	}
	now := w.now() // one reading of the clock: the instant of the opening event is the instant the window starts at (A1182)
	in, err := r.validate(now)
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
	res, err := w.openIn(ctx, tx, now, r, in)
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

// OpenIn opens the watch of one remedy in the caller's transaction and commits nothing: the caller's own writes and the watch are one transaction, which is how Outcome opens the watch of a remedy in the
// transaction that stores the remedy's ACHIEVED verdict (A1132) or its finding (A1147). The transaction must be READ COMMITTED on Outcome's own login. It writes what OpenWatch writes, in the same
// order; a replay of a watch that is on the verified Record writes nothing and returns it. On any error the caller rolls its transaction back: nothing of this call is left.
func (w *Writer) OpenIn(ctx context.Context, tx pgx.Tx, r OpenRequest) (OpenResult, error) {
	if err := w.ready(ctx); err != nil {
		return OpenResult{}, err
	}
	now := w.now()
	in, err := r.validate(now)
	if err != nil {
		return OpenResult{}, err
	}
	if res, ok, err := w.openedAlready(ctx, r, in); err != nil || ok {
		return res, err
	}
	return w.openIn(ctx, tx, now, r, in)
}

// openIn writes the events and the rows in the caller's transaction, in order: the opening event and the row, the first read of the original, and for a found original the incident and the close.
func (w *Writer) openIn(ctx context.Context, tx pgx.Tx, now time.Time, r OpenRequest, in instants) (OpenResult, error) {
	id, err := w.IDs.ID("prw")
	if err != nil {
		return OpenResult{}, fmt.Errorf("%sthe watch id: %w", errPrefix, err)
	}
	payload := contracts.RecordEventV4PostRemedyWatchOpenedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(id), DecisionId: contracts.CommonV1DecisionId(r.DecisionID),
		SlotKey: contracts.CommonV2SlotKey(r.SlotKey), GrantId: contracts.CommonV1GrantId(r.GrantID), OpensAt: contracts.CommonV1Timestamp(in.opens.Format(timestampLayout)),
		ClosesAt: contracts.CommonV1Timestamp(in.closes.Format(timestampLayout))}
	eventID, _, err := w.appendEvent(ctx, tx, now, r.TenantID, r.CorrelationID, EventWatchOpened, id, payload)
	if err != nil {
		return OpenResult{}, err
	}
	// A1217 (migration 0067): the writer computed closes_at once, from the pack's window, and wrote both times in the event; the database takes neither a window nor an instant and copies both from it.
	if _, err := tx.Exec(ctx, `SELECT post_remedy_watch_open($1, $2, $3, $4, $5, $6)`,
		id, r.DecisionID, r.SlotKey, int32(r.SlotEpoch), r.GrantID, eventID); err != nil { // #nosec G115 -- SlotEpoch is checked 1..MaxInt32 in the request check above
		return OpenResult{}, refusal(err)
	}
	res := OpenResult{WatchID: id, EventID: eventID, OpensAt: in.opens, ClosesAt: in.closes}
	readID, readEventID, readHash, err := w.firstReadIn(ctx, tx, now, r)
	if err != nil {
		return OpenResult{}, err
	}
	res.FirstReadID, res.FirstReadEventID = readID, readEventID
	if r.FirstRead.Answer != AnswerFound {
		return res, nil
	}
	// the original landed before the watch opened: the incident opens at once and the watch closes with a late success, so that no later step can give the room back
	row := watchRow{WatchID: id, DecisionID: r.DecisionID, SlotKey: r.SlotKey, SlotEpoch: int32(r.SlotEpoch), GrantID: r.GrantID, State: stateOpen, OpenedEventID: eventID, OpensAt: in.opens, ClosesAt: in.closes} // #nosec G115 -- SlotEpoch is checked 1..MaxInt32 in the request check above
	late := CloseRequest{TenantID: r.TenantID, CorrelationID: r.CorrelationID, WatchID: id, Late: &LateSuccess{FindingID: readID, FindingEventID: readEventID, Unit: r.FirstRead.Unit, Magnitude: r.FirstRead.Magnitude}}
	closed, err := w.closeIn(ctx, tx, late, row, now, lateProof{unit: r.FirstRead.Unit, magnitude: r.FirstRead.Magnitude, hash: readHash})
	if err != nil {
		return OpenResult{}, err
	}
	res.Closed = &closed
	return res, nil
}

// firstReadIn writes the first read of the original as a VERIFICATION_READ of core-outcome, under the original's correlation, and returns its object_ref, its event id and the payload hash its chain row
// carries. It writes no slot finding: the original's epoch is released and the database refuses a finding on it (A1133).
func (w *Writer) firstReadIn(ctx context.Context, tx pgx.Tx, now time.Time, r OpenRequest) (readID, eventID, hash string, err error) {
	f := r.FirstRead
	readID, err = w.IDs.ID(prefixRead)
	if err != nil {
		return "", "", "", fmt.Errorf("%sthe first read's id: %w", errPrefix, err)
	}
	payload := contracts.RecordEventV4EffectFindingPayload{FindingAnswer: contracts.RecordEventV4EffectFindingPayloadFindingAnswer(f.Answer), Capability: contracts.CommonV1PackId(f.Capability),
		TargetRef: contracts.CommonV1ResourceRef(f.TargetRef), AsOf: contracts.CommonV1Timestamp(f.AsOf.UTC().Truncate(time.Millisecond).Format(timestampLayout)), InFlightHorizonSeconds: *f.InFlightHorizonSeconds}
	eventID, hash, err = w.appendEvent(ctx, tx, now, r.TenantID, f.CorrelationID, EventRead, readID, payload)
	if err != nil {
		return "", "", "", err
	}
	return readID, eventID, hash, nil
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
	if row.SlotKey != r.SlotKey || int64(row.SlotEpoch) != r.SlotEpoch || row.GrantID != r.GrantID || row.ClosesAt.Sub(row.OpensAt) != in.closes.Sub(in.opens) {
		return OpenResult{}, false, fmt.Errorf("%w: watch %s", ErrConflict, id)
	}
	return OpenResult{WatchID: id, EventID: row.OpenedEventID, OpensAt: row.OpensAt, ClosesAt: row.ClosesAt, Replayed: true}, true, nil
}

// watchRow is a watch as post_remedy_watch_read returns it.
type watchRow struct {
	WatchID, DecisionID, SlotKey, GrantID, State, OpenedEventID string
	SlotEpoch                                                   int32
	OpensAt, ClosesAt                                           time.Time
	Result, IncidentID, ClosedEventID, EvidenceHash             *string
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
	err := q.QueryRow(ctx, `SELECT post_remedy_watch_id, decision_id, slot_key, slot_epoch, grant_id, opens_at, closes_at, state, result, closed_at, incident_id, opened_event_id, closed_event_id, evidence_hash
		FROM post_remedy_watch_read($1)`, id).
		Scan(&r.WatchID, &r.DecisionID, &r.SlotKey, &r.SlotEpoch, &r.GrantID, &r.OpensAt, &r.ClosesAt, &r.State, &r.Result, &r.ClosedAt, &r.IncidentID, &r.OpenedEventID, &r.ClosedEventID, &r.EvidenceHash)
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

// After never fires: this clock is pinned to one instant and nothing waits on it.
func (f fixedClock) After(time.Duration) <-chan time.Time { return nil }
