package exposure_test

// TRU-17, A1134 (D6; REQ-TRU-014, REQ-EXE-009, REQ-VER-007; INV-32, INV-37, INV-21), with A1131: a real effect is never refused from the Record. The incident records the full realised magnitude
// (INCIDENT_OPENED, Outcome); Trust records any excess over the reservation as EXPOSURE_RECORDED for the DIFFERENCE, and when the reservation was already released the whole realised magnitude is the
// excess. The meter may go over its cap, because the effect really happened; once it is over, it refuses every new reservation. SYNTHETIC data only.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

func recordedPayload(t *testing.T, e event) contracts.RecordEventV4ExposureRecordedPayload {
	t.Helper()
	var p contracts.RecordEventV4ExposureRecordedPayload
	decodeStrict(t, e.Payload, &p)
	return p
}

// Realised above the reservation: the excess is recorded for the difference, the meter goes over its cap (the effect happened) and the next reservation is refused with the existing 23X01.
// The arithmetic of `used` then decides what is admitted after a release.
func TestARealisedMagnitudeAboveTheReservationIsRecordedForTheDifferenceAndTheMeterGoesOverItsCap(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 800)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 150)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 900)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")

	d := w.driver(tenantA)
	rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || actions(rep)[exposure.Recorded] != 1 {
		t.Fatalf("report %+v, %v; want one Recorded", rep, err)
	}
	evs := w.events(t, tenantA, evRecorded)
	if len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RECORDED events, want 1", len(evs))
	}
	want := contracts.RecordEventV4ExposureRecordedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 100, UsedMagnitude: 1050, LimitMagnitude: 1000, IncidentId: "inc_synth01"}
	if p := recordedPayload(t, evs[0]); p != want {
		t.Fatalf("payload %+v, want %+v: the magnitude is 900 - 800, the meter is over its cap (1050 of 1000)", p, want)
	}
	if used, limit := w.used(t, w.trustA); used != 1050 || limit != 1000 {
		t.Fatalf("exposure_read says %d of %d, want 1050 of 1000", used, limit)
	}
	w.allow(t, tenantA, "dec_aa03")
	m := w.meter(w.trustA, 0)
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 1)); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("a reservation of 1 over the cap: got %v, want ErrEnvelopeExceeded", err)
	}
	// the other decision's watch closes with no late success: 150 comes back, and `used` is 900
	w.watchClosed(t, tenantA, "dec_aa02", "prw_synth02", noLate, "")
	if rep, err := d.ProcessWatchClosed(ctx(t), tenantA); err != nil || actions(rep)[exposure.Released] != 1 {
		t.Fatalf("release run: %+v, %v", rep, err)
	}
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 101)); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("101 on a meter at 900 of 1000: got %v, want ErrEnvelopeExceeded", err)
	}
	if res, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 100)); err != nil || res.Used != 1000 {
		t.Fatalf("100 on a meter at 900 of 1000: %+v, %v; want admitted by the arithmetic of used (1000)", res, err)
	}
	w.verifies(t, tenantA)
}

// The reservation was already released (the watch closed with no late success, and the original's effect arrived after that): the WHOLE realised magnitude is the excess. It is recorded, never dropped.
func TestARealisedMagnitudeOfAReleasedReservationIsRecordedInFull(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed}); err != nil {
		t.Fatal(err)
	}
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 500)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || actions(rep)[exposure.Recorded] != 1 {
		t.Fatalf("report %+v, %v; want one Recorded", rep, err)
	}
	evs := w.events(t, tenantA, evRecorded)
	want := contracts.RecordEventV4ExposureRecordedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 500, UsedMagnitude: 500, LimitMagnitude: 1000, IncidentId: "inc_synth01"}
	if len(evs) != 1 || recordedPayload(t, evs[0]) != want {
		t.Fatalf("events %+v, want one with %+v", evs, want)
	}
	if used, _ := w.used(t, w.trustA); used != 500 {
		t.Fatalf("used %d, want 500: the realised amount is counted though the reservation was released", used)
	}
	if n := w.count(t, "exposure_late_success"); n != 0 {
		t.Fatalf("%d late-success rows, want none: a released reservation has nothing to hold", n)
	}
}

// Realised below the reservation: no excess, so no EXPOSURE_RECORDED (its magnitude is at least 1) and no excess row; the late success only marks the reservation late-held, so its room stays
// taken and a close with no late success can no longer release it.
func TestARealisedMagnitudeBelowTheReservationRecordsNoExcess(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 200)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.LateHeld || rep.Handled[0].ExposureEventID != "" {
		t.Fatalf("report %+v, %v; want one LateHeld and no event", rep, err)
	}
	if n := w.count(t, "exposure_excess"); n != 0 {
		t.Fatalf("%d excess rows, want none", n)
	}
	if evs := w.events(t, tenantA, evRecorded, evReleased); len(evs) != 0 {
		t.Fatalf("%d exposure events, want none", len(evs))
	}
	if n := w.count(t, "exposure_late_success"); n != 1 {
		t.Fatalf("%d late-success rows, want 1", n)
	}
	if used, _ := w.used(t, w.trustA); used != 300 {
		t.Fatalf("used %d, want 300: the room stays taken", used)
	}
	if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed}); !errors.Is(err, exposure.ErrLateSuccessRecorded) {
		t.Fatalf("a release after the late success: got %v, want ErrLateSuccessRecorded", err)
	}
	// a replay writes nothing and says it was handled
	rep, err = w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.AlreadyHandled {
		t.Fatalf("replay %+v, %v; want AlreadyHandled", rep, err)
	}
}

// Realised exactly the reservation: the same, no excess.
func TestARealisedMagnitudeEqualToTheReservationRecordsNoExcess(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	res, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 300})
	if err != nil || res.Excess != 0 || res.EventID != "" || res.Replayed || res.Used != 300 {
		t.Fatalf("%+v, %v; want no excess, no event, used 300", res, err)
	}
	if n := w.count(t, "exposure_excess"); n != 0 || len(w.events(t, tenantA, evRecorded)) != 0 {
		t.Fatal("an excess was recorded for a realised magnitude equal to the reservation")
	}
}

// INV-21: a replay of the same incident writes nothing twice, whether it has an excess or not, at the meter and through the driver.
func TestAReplayOfARealisedMagnitudeWritesNothingTwice(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 300)
	m := w.meter(w.trustA, 0)
	for _, r := range []exposure.LateRequest{
		{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 450},
		{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa02", IncidentID: "inc_synth02", Unit: unit, Magnitude: 100},
	} {
		first, err := m.RecordLate(ctx(t), r)
		if err != nil || first.Replayed {
			t.Fatalf("%s first: %+v, %v", r.IncidentID, first, err)
		}
		before := w.count(t, "exposure_excess") + w.count(t, "exposure_late_success") + len(w.events(t, tenantA, evRecorded))
		again, err := m.RecordLate(ctx(t), r)
		if err != nil || !again.Replayed || again.EventID != "" || again.Used != first.Used {
			t.Fatalf("%s again: %+v, %v; want Replayed, no event, the same meter", r.IncidentID, again, err)
		}
		if after := w.count(t, "exposure_excess") + w.count(t, "exposure_late_success") + len(w.events(t, tenantA, evRecorded)); after != before {
			t.Fatalf("%s: a replay wrote %d rows or events", r.IncidentID, after-before)
		}
	}
	if used, _ := w.used(t, w.trustA); used != 750 {
		t.Fatalf("used %d, want 750 (two reservations of 300 and an excess of 150)", used)
	}
	// the same incident named with another decision or another magnitude is a conflict, never a second excess
	_, err := m.RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa02", IncidentID: "inc_synth01", Unit: unit, Magnitude: 450})
	if !errors.Is(err, exposure.ErrConflict) {
		t.Fatalf("the incident of another decision: got %v, want ErrConflict", err)
	}
}

// A real effect with no reservation behind it (the decision reserved nothing) is never refused as "not reserved": the whole realised magnitude is the excess, in the unit's meter. A unit
// with no envelope has no meter to count it in, and that is an error the caller sees, not a silent drop.
func TestARealEffectWithNoReservationIsRecordedInFullAndNeverRefusedAsNotReserved(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	res, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 120})
	if err != nil || res.Excess != 120 || res.EventID == "" || res.Used != 120 {
		t.Fatalf("%+v, %v; want the whole 120 recorded", res, err)
	}
	if errors.Is(err, exposure.ErrNoReservation) {
		t.Fatal("a real effect was refused as not reserved")
	}
	_, err = w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa02", IncidentID: "inc_synth02", Unit: "ex.unit.other", Magnitude: 5})
	if !errors.Is(err, exposure.ErrNoEnvelope) {
		t.Fatalf("a unit with no meter: got %v, want ErrNoEnvelope (an error the caller sees)", err)
	}
	if n := w.count(t, "exposure_excess"); n != 1 {
		t.Fatalf("%d excess rows, want 1", n)
	}
}

// Through the driver: a late success whose decision holds no reservation is recorded in full; the driver has no "not reserved" refusal for a real effect.
func TestTheDriverRecordsALateSuccessOfADecisionWithNoReservation(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 120)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.Recorded {
		t.Fatalf("report %+v, %v; want one Recorded", rep, err)
	}
	if used, _ := w.used(t, w.trustA); used != 120 {
		t.Fatalf("used %d, want 120", used)
	}
}

// A late success whose unit is not the reservation's is still refused (the database's entry decides), and records nothing.
func TestALateSuccessInAnotherUnitThanTheReservationsRecordsNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.envelope(t, tenantA, "ex.unit.other", 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	_, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: "ex.unit.other", Magnitude: 900})
	if !errors.Is(err, exposure.ErrUnitMismatch) {
		t.Fatalf("got %v, want ErrUnitMismatch", err)
	}
	if n := w.count(t, "exposure_excess") + w.count(t, "exposure_late_success"); n != 0 {
		t.Fatalf("%d rows written", n)
	}
}

// The driver no longer needs the realised magnitude to equal the reservation (A1134: the "equal to the reservation" assumption is removed): an incident far above it is recorded, not refused.
func TestTheDriverDoesNotAssumeTheRealisedMagnitudeEqualsTheReservation(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 10)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 5000)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || actions(rep)[exposure.Recorded] != 1 {
		t.Fatalf("report %+v, %v; want one Recorded", rep, err)
	}
	evs := w.events(t, tenantA, evRecorded)
	if len(evs) != 1 || recordedPayload(t, evs[0]).Magnitude != 4990 {
		t.Fatalf("events %+v, want an excess of 4990", evs)
	}
	if used, limit := w.used(t, w.trustA); used != 5000 || limit != 1000 {
		t.Fatalf("meter %d of %d, want 5000 of 1000", used, limit)
	}
}

// A forced append failure rolls the excess back with the event (EC-E16): no excess row, no late-success row, the meter where it was.
func TestAForcedAppendFailureRollsBackTheExcess(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	_, err := w.meter(w.trustA, 1).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 500})
	if !errors.Is(err, exposure.ErrRecord) {
		t.Fatalf("got %v, want ErrRecord", err)
	}
	if n := w.count(t, "exposure_excess") + w.count(t, "exposure_late_success"); n != 0 {
		t.Fatalf("%d rows left after the failed append", n)
	}
	if used, _ := w.used(t, w.trustA); used != 300 {
		t.Fatalf("used %d, want 300", used)
	}
}
