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

// Action is what the Driver did with one close of a watch.
type Action string

// The five answers. Released and Recorded wrote an event; the others wrote none and say why.
const (
	Released         Action = "RELEASED"          // the watch closed with no late success: the room is free, EXPOSURE_RELEASED written
	Recorded         Action = "RECORDED"          // a late success: EXPOSURE_RECORDED written, the room stays taken
	AlreadyHandled   Action = "ALREADY_HANDLED"   // the Record (or the database, in a race) already holds the exposure event for the decision
	NoReservation    Action = "NO_RESERVATION"    // the decision holds no reservation (no envelope was declared for the remedy): nothing to give back or keep
	AwaitingIncident Action = "AWAITING_INCIDENT" // a late success whose INCIDENT_OPENED is not on the Record yet: the next run takes it
)

// Handled is one close of a watch and what became of it. ExposureEventID is set for Released and Recorded.
type Handled struct {
	WatchEventID    string
	DecisionID      string
	Action          Action
	ExposureEventID string
}

// Report lists what one run did, in the order of the Record.
type Report struct{ Handled []Handled }

// Driver acts on Outcome's POST_REMEDY_WATCH_CLOSED (A893, A1113): it reads the tenant's verified Record rows and, for each close not yet handled, calls the meter. It reads no Outcome table and
// holds no state: whether a close is handled is read from the Record (an EXPOSURE_RELEASED or EXPOSURE_RECORDED of the decision) and, in a race, from the database's own idempotence.
//
// A confirmed remedy releases nothing, however the Record shows it: only the close of the watch does (SR on docs#314). Nothing on the Record says that a remedy was undone (CORRECTION_CONFIRMED is an
// effect state of Trust's reading, carried by no event), so the Driver does not release for REMEDY_UNDONE; the Meter can (Release with RemedyUndone) once a source for it is ruled.
type Driver struct {
	Rows  RecordRows
	Meter *Meter
}

// ProcessWatchClosed handles every close of a watch of the tenant that Trust has not handled. Only events core-outcome wrote count: an event of the same type from another emitter is ignored. A
// close or an incident that is not the contract's payload, a close Trust cannot turn into an exposure event, and the refusals of the meter are errors, joined; the other closes of the run are
// still handled and the Report lists them.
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
			continue
		}
		rep.Handled = append(rep.Handled, h)
		switch h.Action {
		case Released:
			view.released[h.DecisionID] = true
		case Recorded:
			view.recorded[h.DecisionID] = true
		}
	}
	return rep, errors.Join(errs...)
}

type closedWatch struct {
	row chain.Row
	p   contracts.RecordEventV4PostRemedyWatchClosedPayload
}

type incident struct {
	decision  string
	unit      string
	magnitude int64
}

// view is what the Record says, once read: the closes of Outcome's watches, its incidents, and the decisions Trust has already released or recorded.
type view struct {
	closed    []closedWatch
	incidents map[string]incident
	released  map[string]bool
	recorded  map[string]bool
}

// read sorts the rows into a view. A row that is of a type Trust acts on and is not the contract's payload is an error of its own and is left out; nothing is guessed from it.
func read(rows []chain.Row) (view, []error) {
	v := view{incidents: map[string]incident{}, released: map[string]bool{}, recorded: map[string]bool{}}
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
				continue
			}
			v.incidents[string(p.IncidentId)] = incident{decision: string(p.DecisionId), unit: string(p.Unit), magnitude: p.Magnitude}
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
			v.recorded[string(p.DecisionId)] = true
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
		res, err := d.Meter.Release(ctx, ReleaseRequest{TenantID: tenantID, CorrelationID: c.row.CorrelationID, DecisionID: decision, Reason: WatchClosed})
		return answer(h, Released, res, err)
	case contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS:
		if v.recorded[decision] {
			h.Action = AlreadyHandled
			return h, nil
		}
		if c.p.IncidentId == nil {
			return h, fmt.Errorf("%w: a late success names no incident", ErrIncomplete)
		}
		inc, ok := v.incidents[string(*c.p.IncidentId)]
		if !ok {
			h.Action = AwaitingIncident
			return h, nil
		}
		if inc.decision != decision {
			return h, fmt.Errorf("%w: the incident is another decision's", ErrIncomplete)
		}
		res, err := d.Meter.RecordLate(ctx, LateRequest{TenantID: tenantID, CorrelationID: c.row.CorrelationID, DecisionID: decision, IncidentID: string(*c.p.IncidentId), Unit: inc.unit, Magnitude: inc.magnitude})
		return answer(h, Recorded, res, err)
	}
	return h, ErrMalformedEvent // unreachable: the generated type admits the two results only
}

// answer turns the meter's result into what the Driver reports. A decision with no reservation has nothing to release or keep; every other refusal is the caller's error.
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
