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
//  2. NO_LATE_SUCCESS only when the window is over by the injected clock (ErrWindowOpen) and no finding says the original effect exists (ErrLateSuccessFound);
//  3. LATE_SUCCESS only when the named finding, read from the verified Record and from the slot finding, says the original exists (FOUND, EFFECT_CONFIRMED, this slot key, an epoch before the remedy's),
//     and the unit and magnitude are the exposure Trust reserved for the remedy's decision (ErrNoLateSuccess, ErrNotReserved);
//  4. the events and the rows are written in one transaction, each event first: for a late success INCIDENT_OPENED and incident_open, then POST_REMEDY_WATCH_CLOSED and post_remedy_watch_close. A
//     refused append is ErrRecord and leaves nothing. If the database says the watch closed meanwhile, the transaction is rolled back and the answer is the winner's close, as a replay.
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
)

// lateProof is what a late success was proven to be: the exposure, as Trust reserved it.
type lateProof struct {
	unit      string
	magnitude int64
}

// closeIn writes the events and the rows in the caller's transaction.
func (w *Writer) closeIn(ctx context.Context, tx pgx.Tx, r CloseRequest, row watchRow, now time.Time, proof lateProof) (CloseResult, error) {
	stamp := contracts.CommonV1Timestamp(now.Format(timestampLayout))
	res := CloseResult{WatchID: r.WatchID, Result: r.kind(), ClosedAt: now}
	closed := contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(r.WatchID), DecisionId: contracts.CommonV1DecisionId(row.DecisionID),
		SlotKey: contracts.CommonV2SlotKey(row.SlotKey), ClosedAt: stamp, Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS}
	var incident any // the incident id the close names: SQL NULL for a close with no late success
	if r.Late != nil {
		id, err := w.IDs.ID(prefixIncident)
		if err != nil {
			return CloseResult{}, fmt.Errorf("%sthe incident id: %w", errPrefix, err)
		}
		opened := contracts.RecordEventV4IncidentOpenedPayload{IncidentId: contracts.RecordEventV4IncidentId(id), DecisionId: contracts.CommonV1DecisionId(row.DecisionID),
			SlotKey: contracts.CommonV2SlotKey(row.SlotKey), Unit: contracts.RecordEventV4ExposureUnit(proof.unit), Magnitude: proof.magnitude, OpenedAt: stamp,
			Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS}
		incEvent, err := w.append(ctx, tx, now, r.TenantID, r.CorrelationID, EventIncidentOpened, id, opened)
		if err != nil {
			return CloseResult{}, err
		}
		if _, err := tx.Exec(ctx, `SELECT incident_open($1, $2, $3, $4, $5, $6, $7)`, id, row.DecisionID, row.SlotKey, row.SlotEpoch, proof.unit, proof.magnitude, incEvent); err != nil {
			return CloseResult{}, refusal(err)
		}
		inc := contracts.RecordEventV4IncidentId(id)
		closed.Result, closed.IncidentId = contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS, &inc
		incident, res.IncidentID, res.IncidentEventID = id, id, incEvent
	}
	closeEvent, err := w.append(ctx, tx, now, r.TenantID, r.CorrelationID, EventWatchClosed, r.WatchID, closed)
	if err != nil {
		return CloseResult{}, err
	}
	if _, err := tx.Exec(ctx, `SELECT post_remedy_watch_close($1, $2, $3, $4)`, r.WatchID, res.Result, incident, closeEvent); err != nil {
		return CloseResult{}, refusal(err)
	}
	res.EventID = closeEvent
	return res, nil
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
	}
	return res, nil
}

// noOriginalFinding is the check of a close with no late success: no slot finding of this tenant says the original effect exists, at an epoch of the slot before the remedy's. The remedy's own epoch is
// the remedy and is not read here. One such finding forbids the close, whatever the clock says (A893, A1026): the watch closes with a late success or stays open.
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

// proveLate checks a late success against what the database and the verified Record hold, and believes nothing in the request but the names it gives. The finding must be (a) a slot finding of this
// tenant, of this slot key, at an epoch before the remedy's, reading EFFECT_CONFIRMED and naming the event, and (b) that event on the verified Record: a VERIFICATION_READ written by core-outcome
// for this tenant, with the finding's id as its object_ref and the answer FOUND. The exposure is the one Trust reserved for the remedy's decision (its EXPOSURE_RESERVED), in the unit and the
// magnitude it was reserved in: this package makes up no figure.
func (w *Writer) proveLate(ctx context.Context, r CloseRequest, row watchRow) (lateProof, error) {
	var key, state, ref string
	var epoch int32
	err := w.Pool.QueryRow(ctx, `SELECT slot_key, slot_epoch, effect_state, read_ref FROM effect_slot_finding WHERE tenant_id = $1 AND finding_id = $2`, r.TenantID, r.Late.FindingID).Scan(&key, &epoch, &state, &ref)
	if errors.Is(err, pgx.ErrNoRows) {
		return lateProof{}, fmt.Errorf("%w: no such finding", ErrNoLateSuccess)
	}
	if err != nil {
		return lateProof{}, refusal(err)
	}
	if key != row.SlotKey || epoch >= row.SlotEpoch || state != slotEffectConfirmd || ref != r.Late.FindingEventID {
		return lateProof{}, fmt.Errorf("%w: the finding is not a confirmation of this slot's original", ErrNoLateSuccess)
	}
	rows, err := w.verifiedRows(ctx, r.TenantID)
	if err != nil {
		return lateProof{}, err
	}
	if !isFoundFinding(rows, r.TenantID, r.Late.FindingEventID, r.Late.FindingID) {
		return lateProof{}, fmt.Errorf("%w: the Record holds no FOUND finding by that event", ErrNoLateSuccess)
	}
	u, magnitude, ok, err := reservedFor(rows, r.TenantID, row.DecisionID)
	if err != nil {
		return lateProof{}, fmt.Errorf("%w: %w", ErrUnreadableRecord, err)
	}
	if !ok || u != r.Late.Unit || magnitude != r.Late.Magnitude {
		return lateProof{}, ErrNotReserved
	}
	return lateProof{unit: u, magnitude: magnitude}, nil
}
