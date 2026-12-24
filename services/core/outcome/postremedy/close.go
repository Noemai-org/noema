package postremedy

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// validate checks a close request before anything is read or written.
func (r CloseRequest) validate() error {
	var problem string
	switch {
	case !tenantRe.MatchString(r.TenantID):
		problem = "the tenant"
	case !correlationRe.MatchString(r.CorrelationID):
		problem = "the correlation"
	case !watchRe.MatchString(r.WatchID):
		problem = "the watch"
	case r.Late != nil && !findingRe.MatchString(r.Late.FindingID):
		problem = "the finding"
	case r.Late != nil && !eventIDRe.MatchString(r.Late.FindingEventID):
		problem = "the finding's event"
	case r.Late != nil && !unitRe.MatchString(r.Late.Unit):
		problem = "the unit"
	case r.Late != nil && !magnitudeInRange(r.Late.Magnitude):
		problem = "the magnitude"
	}
	if problem != "" {
		return fmt.Errorf("%w: %s", ErrRequest, problem)
	}
	return nil
}

func (r CloseRequest) kind() string {
	if r.Late != nil {
		return LateSuccessed
	}
	return NoLateSuccess
}

// CloseWatch closes a watch, once, with the Record event that says so. In order, failing closed at each step and writing nothing until the step before it holds:
//
//  1. the request is well formed (ErrRequest); the watch exists for this tenant (ErrNoSuchWatch); a watch that closed already is a replay of its close, or ErrClosedDifferently when the request asks
//     for the other result;
//  2. NO_LATE_SUCCESS only when the window is over by the injected clock (ErrWindowOpen), no finding says the original exists (ErrLateSuccessFound) and the verified Record holds no incident of the
//     watch (ErrIncidentOnWatch, A1129). The database refuses the same close when an incident exists, and a close that races an incident is refused by it as well: never both;
//  3. LATE_SUCCESS only when the named read is, on the verified Record, a FOUND VERIFICATION_READ that Outcome wrote for this tenant after the watch opened (ErrNoLateSuccess). The close carries the
//     payload_hash of that read's chain row as its evidence hash (A1133). The unit and the magnitude are the caller's and are recorded in full (A1134);
//  4. the events and the rows are written in one transaction, each event first: for a late success OpenIncident (INCIDENT_OPENED and incident_open), then POST_REMEDY_WATCH_CLOSED and
//     post_remedy_watch_close. A refused append is ErrRecord and leaves nothing. If the database says the watch closed meanwhile, the transaction is rolled back and the answer is the winner's close, as a
//     replay.
//
// A result is returned only when what it says is on the Record; any error returns an empty result.
func (w *Writer) CloseWatch(ctx context.Context, r CloseRequest) (CloseResult, error) {
	if err := w.ready(ctx); err != nil {
		return CloseResult{}, err
	}
	if err := r.validate(); err != nil {
		return CloseResult{}, err
	}
	row, found, err := w.readWatch(ctx, r.WatchID)
	if err != nil {
		return CloseResult{}, err
	}
	if !found {
		return CloseResult{}, fmt.Errorf("%w: %s", ErrNoSuchWatch, r.WatchID)
	}
	if row.State != stateOpen {
		return w.replayedClose(ctx, r, row)
	}
	now := w.now()
	var proof lateProof
	if r.Late == nil {
		if now.Before(row.ClosesAt) {
			return CloseResult{}, fmt.Errorf("%w: it closes at %s", ErrWindowOpen, row.ClosesAt.Format(timestampLayout))
		}
		if err := w.noOriginalFinding(ctx, r.TenantID, row); err != nil {
			return CloseResult{}, err
		}
		if err := w.noIncident(ctx, r.TenantID, row.DecisionID); err != nil {
			return CloseResult{}, err
		}
	} else if proof, err = w.proveLate(ctx, r, row); err != nil {
		return CloseResult{}, err
	}
	tx, err := w.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return CloseResult{}, fmt.Errorf("%sbegin: %w", errPrefix, err)
	}
	res, err := w.closeIn(ctx, tx, r, row, now, proof)
	if err != nil {
		err = w.fail(ctx, tx, err)
		if again, ok, rerr := w.readWatch(ctx, r.WatchID); rerr == nil && ok && again.State != stateOpen {
			// another closer committed first: its close is the watch's, and ours left nothing
			return w.replayedClose(ctx, r, again)
		}
		if r.Late == nil && errors.Is(err, ErrRefused) {
			// an incident that committed while this close waited: the database refused the close, and the Record says why
			if ierr := w.noIncident(ctx, r.TenantID, row.DecisionID); errors.Is(ierr, ErrIncidentOnWatch) {
				return CloseResult{}, errors.Join(ierr, err)
			}
		}
		return CloseResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return CloseResult{}, fmt.Errorf("%scommit close of %s: %w", errPrefix, r.WatchID, err)
	}
	return res, nil
}

const (
	stateOpen      = "OPEN"
	prefixIncident = "inc"
	prefixRead     = "evr"
)

// lateProof is what a late success was proven to be: the effect the caller read, and the hash of the read on the Record that says so.
type lateProof struct {
	unit      string
	magnitude int64
	hash      string
}

// noIncident reads the verified Record and refuses with ErrIncidentOnWatch when it holds an incident of the decision (A1129).
func (w *Writer) noIncident(ctx context.Context, tenantID, decisionID string) error {
	rows, err := w.verifiedRows(ctx, tenantID)
	if err != nil {
		return err
	}
	on, err := incidentFor(rows, tenantID, decisionID)
	if err != nil {
		return errors.Join(ErrUnreadableRecord, err)
	}
	if on {
		return ErrIncidentOnWatch
	}
	return nil
}

// closeIn writes the events and the rows in the caller's transaction. A late close opens the incident first, in the same transaction, because the database takes an incident only on an OPEN watch.
func (w *Writer) closeIn(ctx context.Context, tx pgx.Tx, r CloseRequest, row watchRow, now time.Time, proof lateProof) (CloseResult, error) {
	stamp := contracts.CommonV1Timestamp(now.Format(timestampLayout))
	res := CloseResult{WatchID: r.WatchID, Result: r.kind(), ClosedAt: now}
	closed := contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(r.WatchID), DecisionId: contracts.CommonV1DecisionId(row.DecisionID),
		SlotKey: contracts.CommonV2SlotKey(row.SlotKey), ClosedAt: stamp, Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS}
	var incident, evidence any // the incident id and the evidence hash the close names: SQL NULL for a close with no late success
	if r.Late != nil {
		inc, err := w.incidentIn(ctx, tx, now, r.TenantID, r.CorrelationID, row, proof.unit, proof.magnitude, false)
		if err != nil {
			return CloseResult{}, err
		}
		id, hash := contracts.RecordEventV4IncidentId(inc.IncidentID), contracts.CommonV1Hash(proof.hash)
		closed.Result, closed.IncidentId, closed.EvidenceHash = contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS, &id, &hash
		incident, evidence = inc.IncidentID, proof.hash
		res.IncidentID, res.IncidentEventID, res.EvidenceHash = inc.IncidentID, inc.EventID, proof.hash
	}
	closeEvent, _, err := w.appendEvent(ctx, tx, now, r.TenantID, r.CorrelationID, EventWatchClosed, r.WatchID, closed)
	if err != nil {
		return CloseResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT post_remedy_watch_close($1, $2, $3::text, $4::text, $5)`, r.WatchID, res.Result, incident, evidence, closeEvent); err != nil {
		return CloseResult{}, refusal(err)
	}
	res.EventID = closeEvent
	return res, nil
}

// OpenIncident opens the incident of a watch in the caller's transaction and commits nothing: INCIDENT_OPENED is appended first and incident_open binds the row to it. It is its own operation so that
// the incident and the late close of the watch are one transaction, which the database orders against a close with no late success: incident_open locks the watch row, so of an incident and a
// NO_LATE_SUCCESS close that race, one waits for the other and then fails (A1129). The transaction must be READ COMMITTED on Outcome's own login.
//
// The watch must be OPEN (ErrNoSuchWatch, ErrNotOpen); a second incident of the remedy is ErrConflict. Unit and Magnitude are recorded in full whether or not an exposure was reserved or released
// (A1134). The caller closes the watch with LATE_SUCCESS in the same transaction: an incident committed alone leaves the watch open, with the room kept, which is the safe state.
func (w *Writer) OpenIncident(ctx context.Context, tx pgx.Tx, r IncidentRequest) (IncidentResult, error) {
	if err := w.ready(ctx); err != nil {
		return IncidentResult{}, err
	}
	if err := r.validate(); err != nil {
		return IncidentResult{}, err
	}
	row, found, err := readWatchFrom(ctx, tx, r.WatchID)
	if err != nil {
		return IncidentResult{}, err
	}
	if !found {
		return IncidentResult{}, fmt.Errorf("%w: %s", ErrNoSuchWatch, r.WatchID)
	}
	if row.State != stateOpen {
		return IncidentResult{}, fmt.Errorf("%w: it is %s", ErrNotOpen, row.State)
	}
	return w.incidentIn(ctx, tx, w.now(), r.TenantID, r.CorrelationID, row, r.Unit, r.Magnitude, true)
}

// validate checks an incident request before anything is read or written.
func (r IncidentRequest) validate() error {
	var problem string
	switch {
	case !tenantRe.MatchString(r.TenantID):
		problem = "the tenant"
	case !correlationRe.MatchString(r.CorrelationID):
		problem = "the correlation"
	case !watchRe.MatchString(r.WatchID):
		problem = "the watch"
	case !unitRe.MatchString(r.Unit):
		problem = "the unit"
	case !magnitudeInRange(r.Magnitude):
		problem = "the magnitude"
	}
	if problem != "" {
		return fmt.Errorf("%w: %s", ErrRequest, problem)
	}
	return nil
}

// incidentIn appends INCIDENT_OPENED and calls incident_open in the caller's transaction. With named set the call runs inside a savepoint: when the database refuses it, the savepoint is rolled back so that
// the watch can be read again in the same transaction and the refusal named, and a watch that is no longer open (it closed while this call waited for its lock) is ErrNotOpen. The close of a watch
// passes false: its failure rolls the whole transaction back and CloseWatch reads the watch itself, and its rows then belong to the one transaction, with no sub-transaction between them.
func (w *Writer) incidentIn(ctx context.Context, tx pgx.Tx, now time.Time, tenantID, correlationID string, row watchRow, unit string, magnitude int64, named bool) (IncidentResult, error) {
	id, err := w.IDs.ID(prefixIncident)
	if err != nil {
		return IncidentResult{}, fmt.Errorf("%sthe incident id: %w", errPrefix, err)
	}
	opened := contracts.RecordEventV4IncidentOpenedPayload{IncidentId: contracts.RecordEventV4IncidentId(id), DecisionId: contracts.CommonV1DecisionId(row.DecisionID),
		SlotKey: contracts.CommonV2SlotKey(row.SlotKey), Unit: contracts.RecordEventV4ExposureUnit(unit), Magnitude: magnitude, OpenedAt: contracts.CommonV1Timestamp(now.Format(timestampLayout)),
		Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS}
	eventID, _, err := w.appendEvent(ctx, tx, now, tenantID, correlationID, EventIncidentOpened, id, opened)
	if err != nil {
		return IncidentResult{}, err
	}
	const call = `SELECT incident_open($1, $2, $3, $4, $5, $6, $7)`
	if !named {
		if _, err := tx.Exec(ctx, call, id, row.DecisionID, row.SlotKey, row.SlotEpoch, unit, magnitude, eventID); err != nil {
			return IncidentResult{}, refusal(err)
		}
		return IncidentResult{IncidentID: id, EventID: eventID, OpenedAt: now}, nil
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return IncidentResult{}, fmt.Errorf("%ssavepoint: %w", errPrefix, err)
	}
	if _, err := sp.Exec(ctx, call, id, row.DecisionID, row.SlotKey, row.SlotEpoch, unit, magnitude, eventID); err != nil {
		cause := refusal(err)
		if rerr := w.rollback(ctx, sp); rerr != nil {
			return IncidentResult{}, errors.Join(cause, rerr)
		}
		if again, ok, rerr := readWatchFrom(ctx, tx, row.WatchID); rerr == nil && ok && again.State != stateOpen {
			return IncidentResult{}, fmt.Errorf("%w: it is %s: %w", ErrNotOpen, again.State, cause)
		}
		return IncidentResult{}, cause
	}
	if err := sp.Commit(ctx); err != nil {
		return IncidentResult{}, fmt.Errorf("%srelease savepoint: %w", errPrefix, err)
	}
	return IncidentResult{IncidentID: id, EventID: eventID, OpenedAt: now}, nil
}

// replayedClose answers a request for a watch that is closed: the first close is returned as a replay when the request asks for the same result, and ErrClosedDifferently when it asks for the other.
func (w *Writer) replayedClose(ctx context.Context, r CloseRequest, row watchRow) (CloseResult, error) {
	if str(row.Result) != r.kind() {
		return CloseResult{}, fmt.Errorf("%w: it closed with %s", ErrClosedDifferently, str(row.Result))
	}
	res := CloseResult{WatchID: row.WatchID, Result: str(row.Result), EventID: str(row.ClosedEventID), IncidentID: str(row.IncidentID), Replayed: true}
	if row.ClosedAt != nil {
		res.ClosedAt = row.ClosedAt.UTC()
	}
	if res.IncidentID != "" {
		if err := w.Pool.QueryRow(ctx, `SELECT opened_event_id FROM incident_read($1)`, res.IncidentID).Scan(&res.IncidentEventID); err != nil {
			return CloseResult{}, refusal(err)
		}
		res.EvidenceHash = str(row.EvidenceHash)
	}
	return res, nil
}

// noOriginalFinding is the check of a close with no late success: no slot finding of this tenant says the original effect exists, at an epoch of the slot before the remedy's. The remedy's own epoch is
// the remedy and is not read here. One such finding forbids the close, whatever the clock says (A893, A1026): the watch closes with a late success or stays open. A late success no longer writes a
// slot finding (A1133); the check stays for the findings the finding writer makes.
func (w *Writer) noOriginalFinding(ctx context.Context, tenantID string, row watchRow) error {
	var n int64
	if err := w.Pool.QueryRow(ctx, `SELECT count(*) FROM effect_slot_finding WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch < $3 AND effect_state = $4`,
		tenantID, row.SlotKey, row.SlotEpoch, slotEffectConfirmd).Scan(&n); err != nil {
		return refusal(err)
	}
	if n > 0 {
		return ErrLateSuccessFound
	}
	return nil
}

// proveLate checks a late success against the verified Record and believes nothing in the request but the two names it gives: the read must be a FOUND VERIFICATION_READ of core-outcome, of this tenant,
// under that event id and object_ref, taken after the watch opened. The evidence hash is the payload_hash of its chain row. No slot finding is read or required (A1133), and no exposure is read: the
// magnitude is the caller's (A1134). A forged or unverifiable read is ErrNoLateSuccess, and nothing is written.
func (w *Writer) proveLate(ctx context.Context, r CloseRequest, row watchRow) (lateProof, error) {
	rows, err := w.verifiedRows(ctx, r.TenantID)
	if err != nil {
		return lateProof{}, err
	}
	hash, ok := lateEvidence(rows, r.TenantID, r.Late.FindingEventID, r.Late.FindingID, row.OpenedEventID)
	if !ok {
		return lateProof{}, fmt.Errorf("%w: the Record holds no FOUND read of this watch by that event", ErrNoLateSuccess)
	}
	return lateProof{unit: r.Late.Unit, magnitude: r.Late.Magnitude, hash: hash}, nil
}
