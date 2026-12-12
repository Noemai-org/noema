package exposure_test

// TRU-17 (A1113, A879, A893, A912; REQ-TRU-014, REQ-EXE-009, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-12, INV-21; EC-E16, PERD 32.4): the Meter wraps the three writing functions
// of migration 0063 and appends the matching Record event as core-trust in the SAME transaction. The Record comes first: when the append fails, the function's effect is rolled back with it.
// The payload members are the closed objects of record-event.v4 minor 4.4. SYNTHETIC data only.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

const (
	evReserved = "EXPOSURE_RESERVED"
	evReleased = "EXPOSURE_RELEASED"
	evRecorded = "EXPOSURE_RECORDED"
)

func reserveReq(decision string, magnitude int64) exposure.ReserveRequest {
	return exposure.ReserveRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: decision, Unit: unit, Magnitude: magnitude}
}

// REQ-TRU-014, INV-37, INV-11: a reservation writes EXPOSURE_RESERVED as core-trust, schema 4.0, with the function's own used and limit and the reservation's unit and magnitude.
func TestReserveWritesExposureReservedWithTheFunctionsUsedAndLimit(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	w.allow(t, tenantA, "dec_aa02")
	m := w.meter(w.trustA, 0)
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 300)); err != nil {
		t.Fatal(err)
	}
	res, err := m.Reserve(ctx(t), reserveReq("dec_aa02", 200))
	if err != nil {
		t.Fatal(err)
	}
	if res.Used != 500 || res.Limit != 1000 || res.Replayed || res.EventID == "" {
		t.Fatalf("the result is %+v; want used 500 of 1000, new, with an event id", res)
	}
	evs := w.events(t, tenantA, evReserved)
	if len(evs) != 2 {
		t.Fatalf("%d EXPOSURE_RESERVED events, want 2", len(evs))
	}
	e := evs[1]
	if e.ID != res.EventID || e.WrittenBy != "core-trust" || e.Actor != "core-trust" || e.Column != "4.4" || e.Signed != "4.4" || e.ObjectRef != "dec_aa02" || e.Correlation != corr {
		t.Fatalf("the event is %+v; want core-trust, actor core-trust, schema 4.0 in the column and the signed body, object dec_aa02, correlation %s", e, corr)
	}
	var p contracts.RecordEventV4ExposureReservedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4ExposureReservedPayload{DecisionId: "dec_aa02", Unit: unit, Magnitude: 200, UsedMagnitude: 500, LimitMagnitude: 1000}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if used, limit := w.used(t, w.trustA); used != 500 || limit != 1000 {
		t.Fatalf("the meter reads %d of %d, want 500 of 1000", used, limit)
	}
	w.verifies(t, tenantA)
}

// EC-E16, PERD 32.4: if the append fails, nothing else happens. A forced append failure leaves no entry row and no event, and the meter is where it was.
func TestAForcedAppendFailureRollsBackTheReservation(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	_, err := w.meter(w.trustA, 1).Reserve(ctx(t), reserveReq("dec_aa01", 300))
	if !errors.Is(err, exposure.ErrRecord) {
		t.Fatalf("got %v, want ErrRecord", err)
	}
	if n := w.count(t, "exposure_entry"); n != 0 {
		t.Fatalf("%d entry rows after the failed append, want none", n)
	}
	if evs := w.events(t, tenantA, evReserved); len(evs) != 0 {
		t.Fatalf("%d events after the failed append, want none", len(evs))
	}
	if used, _ := w.used(t, w.trustA); used != 0 {
		t.Fatalf("the meter holds %d after the failed append, want 0", used)
	}
	if _, err := w.meter(w.trustA, 0).Reserve(ctx(t), reserveReq("dec_aa01", 300)); err != nil {
		t.Fatalf("the same reservation after the failure: %v", err)
	}
}

// The same rule for the release and the late success: the append fails, the room does not move and no row of either table is left.
func TestAForcedAppendFailureRollsBackAReleaseAndALateSuccess(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 200)
	if _, err := w.meter(w.trustA, 1).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed}); !errors.Is(err, exposure.ErrRecord) {
		t.Fatalf("release: got %v, want ErrRecord", err)
	}
	if _, err := w.meter(w.trustA, 1).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa02", IncidentID: "inc_synth01", Unit: unit, Magnitude: 250}); !errors.Is(err, exposure.ErrRecord) {
		t.Fatalf("record late: got %v, want ErrRecord", err)
	}
	if n := w.count(t, "exposure_release") + w.count(t, "exposure_late_success") + w.count(t, "exposure_excess"); n != 0 {
		t.Fatalf("%d release, late-success or excess rows after the failed appends, want none", n)
	}
	if evs := w.events(t, tenantA, evReleased, evRecorded); len(evs) != 0 {
		t.Fatalf("%d events after the failed appends, want none", len(evs))
	}
	if used, _ := w.used(t, w.trustA); used != 500 {
		t.Fatalf("the meter holds %d, want 500", used)
	}
}

// INV-32: a reservation past the envelope is refused with the typed error, and no event is written. Exactly the limit is allowed.
func TestAnEnvelopeExceededIsTheTypedErrorAndWritesNoEvent(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 700)
	w.allow(t, tenantA, "dec_aa02")
	w.allow(t, tenantA, "dec_aa03")
	m := w.meter(w.trustA, 0)
	_, err := m.Reserve(ctx(t), reserveReq("dec_aa02", 301))
	if !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("got %v, want ErrEnvelopeExceeded", err)
	}
	if evs := w.events(t, tenantA, evReserved); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RESERVED events, want 1 (the refused one wrote none)", len(evs))
	}
	if n := w.count(t, "exposure_entry"); n != 1 {
		t.Fatalf("%d entry rows, want 1", n)
	}
	if res, err := m.Reserve(ctx(t), reserveReq("dec_aa03", 300)); err != nil || res.Used != 1000 {
		t.Fatalf("exactly the limit: %+v, %v; want used 1000", res, err)
	}
}

// INV-32: an unreadable meter is not eligible. No envelope in the unit, a decision that is not an ALLOW of the tenant, and a malformed request each have their typed error and write no event.
func TestTheMetersOtherRefusalsAreTypedAndWriteNoEvent(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	m := w.meter(w.trustA, 0)
	cases := []struct {
		name string
		req  exposure.ReserveRequest
		want error
	}{
		{"no envelope in this unit", exposure.ReserveRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Unit: "ex.unit.other", Magnitude: 5}, exposure.ErrNoEnvelope},
		{"not an ALLOW decision of the tenant", reserveReq("dec_zz99", 5), exposure.ErrNotAllowDecision},
		{"a zero magnitude", reserveReq("dec_aa01", 0), exposure.ErrRequest},
		{"a negative magnitude", reserveReq("dec_aa01", -1), exposure.ErrRequest},
		{"a malformed unit", exposure.ReserveRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Unit: "items", Magnitude: 5}, exposure.ErrRequest},
		{"a malformed decision", reserveReq("dec_", 5), exposure.ErrRequest},
		{"a malformed tenant", exposure.ReserveRequest{TenantID: "tenant", CorrelationID: corr, DecisionID: "dec_aa01", Unit: unit, Magnitude: 5}, exposure.ErrRequest},
		{"a malformed correlation", exposure.ReserveRequest{TenantID: tenantA, CorrelationID: "c1", DecisionID: "dec_aa01", Unit: unit, Magnitude: 5}, exposure.ErrRequest},
	}
	for _, c := range cases {
		if _, err := m.Reserve(ctx(t), c.req); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, err, c.want)
		}
	}
	if evs := w.events(t, tenantA, evReserved); len(evs) != 0 {
		t.Fatalf("%d events after the refusals, want none", len(evs))
	}
	if n := w.count(t, "exposure_entry"); n != 0 {
		t.Fatalf("%d entry rows after the refusals, want none", n)
	}
}

// INV-12: the tenant is the login's. A request that names tenant A on tenant B's login reserves nothing of A's and writes no event: B has no such decision.
func TestTheTenantIsTheLoginsAndARequestCannotNameAnother(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.envelope(t, tenantB, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	_, err := w.meter(w.trustB, 0).Reserve(ctx(t), reserveReq("dec_aa01", 5))
	if err == nil {
		t.Fatal("tenant B's login reserved for tenant A's decision")
	}
	if n := w.count(t, "exposure_entry"); n != 0 {
		t.Fatalf("%d entry rows, want none", n)
	}
	if evs := w.events(t, tenantA, evReserved); len(evs) != 0 {
		t.Fatalf("%d events in tenant A's chain, want none", len(evs))
	}
}

// INV-21: the database counts a replay once, and the Record holds one event for it. The replay returns the meter as it stands and writes nothing.
func TestAReplayedReservationWritesNoSecondEvent(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	m := w.meter(w.trustA, 0)
	first, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 300))
	if err != nil {
		t.Fatal(err)
	}
	again, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 300))
	if err != nil || !again.Replayed || again.Used != 300 || again.EventID != "" {
		t.Fatalf("the replay is %+v, %v; want Replayed, used 300 and no new event", again, err)
	}
	if evs := w.events(t, tenantA, evReserved); len(evs) != 1 || evs[0].ID != first.EventID {
		t.Fatalf("%d EXPOSURE_RESERVED events, want the first one only", len(evs))
	}
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 301)); !errors.Is(err, exposure.ErrConflict) {
		t.Fatalf("a replay with another magnitude: got %v, want ErrConflict", err)
	}
}

// A893: EXPOSURE_RELEASED is written when the watch closed with no late success. Its magnitude and unit are the reservation's own, read from the meter's table in the same transaction.
func TestAReleaseOnWatchClosedWritesExposureReleasedAndFreesTheRoom(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 500)
	res, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed})
	if err != nil || res.Used != 500 || res.Limit != 1000 || res.Replayed {
		t.Fatalf("release: %+v, %v; want used 500 of 1000", res, err)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
	e := evs[0]
	if e.WrittenBy != "core-trust" || e.Column != "4.4" || e.Signed != "4.4" || e.ObjectRef != "dec_aa01" {
		t.Fatalf("the event is %+v", e)
	}
	var p contracts.RecordEventV4ExposureReleasedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4ExposureReleasedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 300, Reason: contracts.RecordEventV4ExposureReleasedPayloadReasonWATCHCLOSED, UsedMagnitude: 500, LimitMagnitude: 1000}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if used, _ := w.used(t, w.trustA); used != 500 {
		t.Fatalf("the room is not freed: used %d, want 500", used)
	}
	w.verifies(t, tenantA)
}

// A893: an undone remedy (CORRECTION_CONFIRMED) is the other reason. The Meter writes it, with REMEDY_UNDONE; what tells Trust that a remedy is undone is not on the Record (see the report), so
// no driver calls this.
func TestAReleaseForAnUndoneRemedyCarriesTheReasonRemedyUndone(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.RemedyUndone}); err != nil {
		t.Fatal(err)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 {
		t.Fatalf("%d events, want 1", len(evs))
	}
	var p contracts.RecordEventV4ExposureReleasedPayload
	decodeStrict(t, evs[0].Payload, &p)
	if p.Reason != contracts.RecordEventV4ExposureReleasedPayloadReasonREMEDYUNDONE || p.UsedMagnitude != 0 {
		t.Fatalf("payload %+v, want reason REMEDY_UNDONE and used 0", p)
	}
}

// INV-21: a release is counted once and the Record holds one event. Another reason for a released reservation, a reason outside the closed set, and a reservation that does not exist are typed refusals.
func TestAReleaseIsCountedOnceAndItsRefusalsAreTyped(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	m := w.meter(w.trustA, 0)
	rel := func(d string, r exposure.Reason) (exposure.Result, error) {
		return m.Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: d, Reason: r})
	}
	if _, err := rel("dec_aa01", exposure.WatchClosed); err != nil {
		t.Fatal(err)
	}
	if again, err := rel("dec_aa01", exposure.WatchClosed); err != nil || !again.Replayed || again.EventID != "" {
		t.Fatalf("the same release again: %+v, %v; want Replayed and no event", again, err)
	}
	if _, err := rel("dec_aa01", exposure.RemedyUndone); !errors.Is(err, exposure.ErrConflict) {
		t.Fatalf("another reason: got %v, want ErrConflict", err)
	}
	if _, err := rel("dec_aa01", exposure.Reason("INCIDENT_CLOSED")); !errors.Is(err, exposure.ErrRequest) {
		t.Fatalf("a reason outside the closed set: got %v, want ErrRequest", err)
	}
	if _, err := rel("dec_aa99", exposure.WatchClosed); !errors.Is(err, exposure.ErrNoReservation) {
		t.Fatalf("no such reservation: got %v, want ErrNoReservation", err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want exactly 1", len(evs))
	}
	if _, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 300)); !errors.Is(err, exposure.ErrReleasedReplay) {
		t.Fatalf("a replayed spend of a released reservation: got %v, want ErrReleasedReplay", err)
	}
}

// A893, A1134: a late success keeps the room taken and writes EXPOSURE_RECORDED for the EXCESS of the realised magnitude over the reservation (350 over 300: 50), with the incident. A watch
// that closed after it does not release the room, a replay writes nothing twice, and a late success of a reservation that was already released is recorded in full (100), never refused.
func TestALateSuccessWritesExposureRecordedForTheExcessAndKeepsTheRoomTaken(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 100)
	m := w.meter(w.trustA, 0)
	late := exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 350}
	res, err := m.RecordLate(ctx(t), late)
	if err != nil || res.Used != 450 || res.Limit != 1000 || res.Replayed || res.Excess != 50 {
		t.Fatalf("late success: %+v, %v; want the room still taken and the excess counted (used 450 of 1000, excess 50)", res, err)
	}
	evs := w.events(t, tenantA, evRecorded)
	if len(evs) != 1 || evs[0].WrittenBy != "core-trust" || evs[0].Column != "4.4" || evs[0].ObjectRef != "dec_aa01" {
		t.Fatalf("events %+v", evs)
	}
	var p contracts.RecordEventV4ExposureRecordedPayload
	decodeStrict(t, evs[0].Payload, &p)
	want := contracts.RecordEventV4ExposureRecordedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 50, UsedMagnitude: 450, LimitMagnitude: 1000, IncidentId: "inc_synth01"}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if again, err := m.RecordLate(ctx(t), late); err != nil || !again.Replayed || again.EventID != "" {
		t.Fatalf("the same late success again: %+v, %v; want Replayed and no event", again, err)
	}
	if _, err := m.Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed}); !errors.Is(err, exposure.ErrLateSuccessRecorded) {
		t.Fatalf("a watch that closed after a late success: got %v, want ErrLateSuccessRecorded", err)
	}
	if _, err := m.Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa02", Reason: exposure.WatchClosed}); err != nil {
		t.Fatal(err)
	}
	other := late
	other.DecisionID = "dec_aa02"
	other.IncidentID = "inc_synth02"
	other.Magnitude = 100
	res, err = m.RecordLate(ctx(t), other)
	if err != nil || res.Excess != 100 || res.EventID == "" {
		t.Fatalf("a late success of a released reservation: %+v, %v; want the whole realised magnitude recorded (excess 100) with an event", res, err)
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 2 {
		t.Fatalf("%d EXPOSURE_RECORDED events, want 2", len(evs))
	}
	if used, _ := w.used(t, w.trustA); used != 450 {
		t.Fatalf("used %d, want 450 (300 reserved, 50 and 100 of excess; the released 100 is free)", used)
	}
	w.verifies(t, tenantA)
}

// A late success in another unit than the reservation's is no record of that reservation: the database's own entry decides, never the caller's claim.
func TestALateSuccessInAnotherUnitIsRefusedAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	_, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: "ex.unit.other", Magnitude: 300})
	if !errors.Is(err, exposure.ErrUnitMismatch) {
		t.Fatalf("got %v, want ErrUnitMismatch", err)
	}
	if n := w.count(t, "exposure_late_success"); n != 0 {
		t.Fatalf("%d late-success rows, want none", n)
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 0 {
		t.Fatalf("%d events, want none", len(evs))
	}
}

// Every call carries a deadline (chain.Append refuses a context without one; the Meter refuses first, before any statement).
func TestACallWithoutADeadlineIsRefusedBeforeAnyStatement(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.allow(t, tenantA, "dec_aa01")
	if _, err := w.meter(w.trustA, 0).Reserve(context.Background(), reserveReq("dec_aa01", 5)); !errors.Is(err, exposure.ErrConfig) {
		t.Fatalf("got %v, want ErrConfig", err)
	}
	if n := w.count(t, "exposure_entry"); n != 0 {
		t.Fatalf("%d entry rows, want none", n)
	}
}

// An unwired Meter refuses (fail closed): no pool, no appender, no rollback bound.
func TestAMeterWithoutItsPartsRefuses(t *testing.T) {
	w := newWorld(t)
	good := w.meter(w.trustA, 0)
	for name, m := range map[string]*exposure.Meter{
		"no pool":     {Rec: good.Rec, RollbackTimeout: good.RollbackTimeout},
		"no appender": {Pool: good.Pool, RollbackTimeout: good.RollbackTimeout},
		"no bound":    {Pool: good.Pool, Rec: good.Rec},
	} {
		if _, err := m.Reserve(ctx(t), reserveReq("dec_aa01", 5)); !errors.Is(err, exposure.ErrConfig) {
			t.Errorf("%s: got %v, want ErrConfig", name, err)
		}
	}
}
