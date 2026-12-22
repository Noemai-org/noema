package exposure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

const (
	emitterOutcome = "core-outcome"

	eventWatchClosed    = "POST_REMEDY_WATCH_CLOSED"
	eventIncidentOpened = "INCIDENT_OPENED"
)

// Action is what the Driver did with one close of a watch, or with one expired grant.
type Action string

// The answers. Released, Recorded and ExpiredReleased wrote an event; the others wrote none and say why.
const (
	Released         Action = "RELEASED"          // the watch closed with no late success: the room is free, EXPOSURE_RELEASED written
	Recorded         Action = "RECORDED"          // a late success with an excess over the reservation: EXPOSURE_RECORDED written, the room stays taken
	LateHeld         Action = "LATE_HELD"         // a late success within the reservation: no excess, so no event; the reservation is held late and its room stays taken
	AlreadyHandled   Action = "ALREADY_HANDLED"   // the Record (or the database, in a race) already holds the exposure event for the decision
	NoReservation    Action = "NO_RESERVATION"    // the decision holds no reservation (no envelope was declared for the remedy): nothing to give back or keep
	AwaitingIncident Action = "AWAITING_INCIDENT" // a late success whose INCIDENT_OPENED is not on the Record yet: the next run takes it
	IncidentOnWatch  Action = "INCIDENT_ON_WATCH" // a close with no late success while the Record holds an incident of the decision (A1129): nothing released, the late success recorded instead
	ExpiredReleased  Action = "EXPIRED_RELEASED"  // an unspent grant expired and its decision's room came back: EXPOSURE_RELEASED written, reason GRANT_EXPIRED
	ExpiredKept      Action = "EXPIRED_KEPT"      // an unspent grant expired and its room stayed: another grant of the decision is spent or live, or a late success is held
)

// Handled is one close of a watch and what became of it. ExposureEventID is set for Released and Recorded, and for IncidentOnWatch when its late success was recorded by this run.
type Handled struct {
	WatchEventID    string
	DecisionID      string
	Action          Action
	ExposureEventID string
}

// Report lists what one run did, in the order of the Record.
type Report struct{ Handled []Handled }

// Driver acts on Outcome's POST_REMEDY_WATCH_CLOSED (A893, A1113) and on grant expiry (A1130): it reads the tenant's verified Record rows and, for each close not yet handled, calls the meter. It reads no
// Outcome table and holds no state: whether a close is handled is read from the Record (an EXPOSURE_RELEASED, or an EXPOSURE_RECORDED of the incident) and, in a race, from the database's own idempotence.
//
// A confirmed remedy releases nothing, however the Record shows it: only the close of the watch does (SR on docs#314). The Driver releases only on a watch close and on grant expiry (A1131): it does
// not release for REMEDY_UNDONE and does nothing for CORRECTION_CONFIRMED; the Meter can release for REMEDY_UNDONE (Release with RemedyUndone), and nothing calls it.
type Driver struct {
	Rows  RecordRows
	Meter *Meter
}

// ProcessWatchClosed handles every close of a watch of the tenant that Trust has not handled. Only events core-outcome wrote count: an event of the same type from another emitter is ignored. A
// close or an incident that is not the contract's payload, a close Trust cannot turn into an exposure event, and the refusals of the meter are errors, joined; the other closes of the run are
// still handled and the Report lists them.
//
// A close with no late success is never released while the Record holds an INCIDENT_OPENED of core-outcome for the decision (A1129). The check is made in the release transaction itself, after it
// holds the Record's chain head and before it calls the meter, so an incident cannot be appended between the read and the release; the Record is read, never Outcome's tables (A1113). A close that
// the Record contradicts is the typed error ErrIncidentOnWatch on the run that records the incident's late success instead (A1159); the runs after it skip the watch as AlreadyHandled.
func (d Driver) ProcessWatchClosed(ctx context.Context, tenantID string) (Report, error) {
	if d.Rows == nil || d.Meter == nil {
		return Report{}, ErrConfig
	}
	if !chain.ValidTenantID(tenantID) {
		return Report{}, ErrRequest
	}
	if _, ok := ctx.Deadline(); !ok {
		return Report{}, ErrConfig
	}
	rows, err := d.Rows.Rows(ctx, tenantID)
	if err != nil {
		return Report{}, err
	}
	view, errs := read(rows)
	var rep Report
	for _, c := range view.closed {
		h, err := d.handle(ctx, tenantID, view, c)
		if err != nil {
			errs = append(errs, fmt.Errorf("watch event %s: %w", c.row.EventID, err))
			if h.Action == IncidentOnWatch {
				rep.Handled = append(rep.Handled, h)
			}
			continue
		}
		rep.Handled = append(rep.Handled, h)
		switch h.Action {
		case Released:
			view.released[h.DecisionID] = true
		}
	}
	return rep, errors.Join(errs...)
}

type closedWatch struct {
	row chain.Row
	p   contracts.RecordEventV4PostRemedyWatchClosedPayload
}

type incident struct {
	id        string
	decision  string
	unit      string
	magnitude int64
}

// view is what the Record says, once read: the closes of Outcome's watches, its incidents (by id and, in the order of the Record, by decision), the decisions Trust has already released and the
// incidents it has already recorded. An INCIDENT_OPENED of Outcome that is not the contract's payload sets unreadableIncident: it may be any decision's, so no release rests on that read.
type view struct {
	closed             []closedWatch
	incidents          map[string]incident
	incidentsOf        map[string][]incident
	released           map[string]bool
	recorded           map[string]bool
	unreadableIncident bool
}

// read sorts the rows into a view. A row that is of a type Trust acts on and is not the contract's payload is an error of its own and is left out; nothing is guessed from it.
func read(rows []chain.Row) (view, []error) {
	v := view{incidents: map[string]incident{}, incidentsOf: map[string][]incident{}, released: map[string]bool{}, recorded: map[string]bool{}}
	var errs []error
	bad := func(r chain.Row, what string) {
		errs = append(errs, fmt.Errorf("%w: %s of seq %d", ErrMalformedEvent, what, r.Seq))
	}
	for _, r := range rows {
		switch {
		case r.EventType == eventWatchClosed && r.WrittenBy == emitterOutcome:
			var p contracts.RecordEventV4PostRemedyWatchClosedPayload
			if !decode(r, &p) || (p.Result == contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS && p.IncidentId != nil) {
				bad(r, eventWatchClosed) // the contract refuses an incident on a close with no late success
				continue
			}
			v.closed = append(v.closed, closedWatch{row: r, p: p})
		case r.EventType == eventIncidentOpened && r.WrittenBy == emitterOutcome:
			var p contracts.RecordEventV4IncidentOpenedPayload
			if !decode(r, &p) {
				bad(r, eventIncidentOpened)
				v.unreadableIncident = true
				continue
			}
			inc := incident{id: string(p.IncidentId), decision: string(p.DecisionId), unit: string(p.Unit), magnitude: p.Magnitude}
			v.incidents[inc.id] = inc
			v.incidentsOf[inc.decision] = append(v.incidentsOf[inc.decision], inc)
		case r.EventType == eventReleased && r.WrittenBy == emitter:
			var p contracts.RecordEventV4ExposureReleasedPayload
			if !decode(r, &p) {
				bad(r, eventReleased)
				continue
			}
			v.released[string(p.DecisionId)] = true
		case r.EventType == eventRecorded && r.WrittenBy == emitter:
			var p contracts.RecordEventV4ExposureRecordedPayload
			if !decode(r, &p) {
				bad(r, eventRecorded)
				continue
			}
			v.recorded[string(p.IncidentId)] = true
		}
	}
	return v, errs
}

// decode reads the stored payload of a row into the generated type of the contract: a member the contract does not define, a missing one and an unknown enum value are refused.
func decode(r chain.Row, into any) bool {
	return r.Payload != nil && json.Unmarshal([]byte(*r.Payload), into) == nil
}

func (d Driver) handle(ctx context.Context, tenantID string, v view, c closedWatch) (Handled, error) {
	decision := string(c.p.DecisionId)
	h := Handled{WatchEventID: c.row.EventID, DecisionID: decision}
	switch c.p.Result {
	case contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS:
		if v.released[decision] {
			h.Action = AlreadyHandled
			return h, nil
		}
		var found []incident
		res, err := d.Meter.Release(ctx, ReleaseRequest{TenantID: tenantID, CorrelationID: c.row.CorrelationID, DecisionID: decision, Reason: WatchClosed,
			Recheck: func(rc context.Context) error {
				var rerr error
				found, rerr = d.incidentsOn(rc, tenantID, decision)
				return rerr
			}})
		if errors.Is(err, ErrIncidentOnWatch) {
			return d.incidentOnWatch(ctx, tenantID, v, h, c, found, err)
		}
		return answer(h, Released, res, err)
	case contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS:
		if c.p.IncidentId == nil {
			return h, fmt.Errorf("%w: a late success names no incident", ErrIncomplete)
		}
		if v.recorded[string(*c.p.IncidentId)] {
			h.Action = AlreadyHandled
			return h, nil
		}
		inc, ok := v.incidents[string(*c.p.IncidentId)]
		if !ok {
			h.Action = AwaitingIncident
			return h, nil
		}
		if inc.decision != decision {
			return h, fmt.Errorf("%w: the incident is another decision's", ErrIncomplete)
		}
		res, err := d.Meter.RecordLate(ctx, LateRequest{TenantID: tenantID, CorrelationID: c.row.CorrelationID, DecisionID: decision, IncidentID: inc.id, Unit: inc.unit, Magnitude: inc.magnitude})
		return answerLate(h, res, err)
	}
	return h, ErrMalformedEvent // unreachable: the generated type admits the two results only
}

// incidentsOn is the A1129 re-check, run inside the release transaction once it holds the Record's chain head: it reads the tenant's verified Record again and returns ErrIncidentOnWatch, with the
// incidents it found, when core-outcome has opened one for the decision. Anything it cannot read is an error and releases nothing: an unreadable Record, and an INCIDENT_OPENED of Outcome that is
// not the contract's payload (it may be this decision's).
func (d Driver) incidentsOn(ctx context.Context, tenantID, decision string) ([]incident, error) {
	rows, err := d.Rows.Rows(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	v, _ := read(rows) // a malformed event of another type is reported by the run's own read; only what bears on this decision is judged here
	if v.unreadableIncident {
		return nil, fmt.Errorf("%w: an INCIDENT_OPENED of core-outcome is not the contract's payload, so no release rests on this read", ErrMalformedEvent)
	}
	if found := v.incidentsOf[decision]; len(found) > 0 {
		return found, fmt.Errorf("%w: %d incident(s) of the decision", ErrIncidentOnWatch, len(found))
	}
	return nil, nil
}

// incidentOnWatch handles a close the Record contradicts: nothing is released; the late success of each incident of the decision is recorded, when the Record does not hold it yet (A1129, A1134).
// The returned error is ErrIncidentOnWatch on the run that records, joined with any refusal of the recording: the contradiction is escalated once, not absorbed and not repeated (A1159).
func (d Driver) incidentOnWatch(ctx context.Context, tenantID string, v view, h Handled, c closedWatch, found []incident, cause error) (Handled, error) {
	h.Action = IncidentOnWatch
	errs := []error{cause}
	fresh := false // A1159: this run recorded something for the watch; a run that finds everything recorded already only skips it
	for _, inc := range found {
		if v.recorded[inc.id] {
			continue
		}
		res, err := d.Meter.RecordLate(ctx, LateRequest{TenantID: tenantID, CorrelationID: c.row.CorrelationID, DecisionID: h.DecisionID, IncidentID: inc.id, Unit: inc.unit, Magnitude: inc.magnitude})
		if err != nil {
			errs = append(errs, fmt.Errorf("incident %s: %w", inc.id, err))
			continue
		}
		if res.Replayed {
			continue // the meter held it already (an incident within its reservation writes no event)
		}
		fresh = true
		if h.ExposureEventID == "" {
			h.ExposureEventID = res.EventID
		}
	}
	if !fresh && len(errs) == 1 {
		h.Action = AlreadyHandled // A1159: the refusal was recorded on an earlier run; the watch is skipped, with no error and nothing written
		return h, nil
	}
	return h, errors.Join(errs...)
}

// answer turns the meter's result into what the Driver reports. A decision with no reservation has nothing to release; every other refusal is the caller's error.
func answer(h Handled, wrote Action, res Result, err error) (Handled, error) {
	switch {
	case errors.Is(err, ErrNoReservation):
		h.Action = NoReservation
		return h, nil
	case err != nil:
		return h, err
	case res.Replayed:
		h.Action = AlreadyHandled
		return h, nil
	}
	h.Action, h.ExposureEventID = wrote, res.EventID
	return h, nil
}

// answerLate is answer for a late success: a real effect is never refused as "not reserved" (A1134). An effect within its reservation writes no event and is LateHeld.
func answerLate(h Handled, res Result, err error) (Handled, error) {
	switch {
	case err != nil:
		return h, err
	case res.Replayed:
		h.Action = AlreadyHandled
	case res.EventID == "":
		h.Action = LateHeld
	default:
		h.Action, h.ExposureEventID = Recorded, res.EventID
	}
	return h, nil
}
