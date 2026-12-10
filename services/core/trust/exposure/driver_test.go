package exposure_test

// TRU-17 (A1113, A893, A879; REQ-TRU-014, REQ-EXE-009, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-12, INV-21): Trust reads Outcome's events from the Record and writes its own. A closed watch
// with no late success releases the room (EXPOSURE_RELEASED, WATCH_CLOSED); a late success writes EXPOSURE_RECORDED and the room stays taken; a watch still open, or a remedy that is only confirmed,
// releases nothing. The hand-off is the Record: the Outcome events here are appended through the chain writer as core-outcome on Outcome's login. SYNTHETIC data only.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

const (
	t0 = "2026-12-10T10:00:00.000Z" // SYNTHETIC instants
	t1 = "2026-12-10T10:30:00.000Z"
)

func (w *world) watchOpened(t *testing.T, tenant, decision, watchID string) {
	t.Helper()
	pool := w.outA
	if tenant == tenantB {
		pool = w.outB
	}
	w.outcomeAppends(t, pool, tenant, corr, "POST_REMEDY_WATCH_OPENED", watchID, contracts.RecordEventV4PostRemedyWatchOpenedPayload{
		PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(watchID), DecisionId: contracts.CommonV1DecisionId(decision), SlotKey: slot, GrantId: "grt_synth01", OpensAt: t0, ClosesAt: t1})
}

func (w *world) watchClosed(t *testing.T, tenant, decision, watchID string, result contracts.RecordEventV4PostRemedyWatchClosedPayloadResult, incident string) {
	t.Helper()
	pool := w.outA
	if tenant == tenantB {
		pool = w.outB
	}
	p := contracts.RecordEventV4PostRemedyWatchClosedPayload{
		PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(watchID), DecisionId: contracts.CommonV1DecisionId(decision), SlotKey: slot, ClosedAt: t1, Result: result}
	if incident != "" {
		id := contracts.RecordEventV4IncidentId(incident)
		p.IncidentId = &id
		if result == late {
			h := contracts.CommonV1Hash(evidenceHash)
			p.EvidenceHash = &h // A1133: a LATE_SUCCESS close carries the incident and the verifier's evidence hash
		}
	}
	w.outcomeAppends(t, pool, tenant, corr, "POST_REMEDY_WATCH_CLOSED", watchID, p)
}

func (w *world) incidentOpened(t *testing.T, tenant, decision, incident, u string, magnitude int64) {
	t.Helper()
	pool := w.outA
	if tenant == tenantB {
		pool = w.outB
	}
	w.outcomeAppends(t, pool, tenant, corr, "INCIDENT_OPENED", incident, contracts.RecordEventV4IncidentOpenedPayload{
		IncidentId: contracts.RecordEventV4IncidentId(incident), DecisionId: contracts.CommonV1DecisionId(decision), SlotKey: slot, Unit: contracts.RecordEventV4ExposureUnit(u), Magnitude: magnitude,
		OpenedAt: t1, Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS})
}

// evidenceHash is a SYNTHETIC content hash (sha256: and 64 lower-case hex digits).
const evidenceHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

const (
	noLate = contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS
	late   = contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS
)

func actions(r exposure.Report) map[exposure.Action]int {
	m := map[exposure.Action]int{}
	for _, h := range r.Handled {
		m[h.Action]++
	}
	return m
}

// A893: the late-arrival watch on the original closed with no late success. Trust itself calls exposure_release (trust_rw), writes EXPOSURE_RELEASED with reason WATCH_CLOSED and the room is free.
func TestAWatchClosedWithNoLateSuccessReleasesTheRoomAndWritesExposureReleased(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 500)
	w.watchOpened(t, tenantA, "dec_aa01", watch)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")

	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if a := actions(rep); a[exposure.Released] != 1 || len(rep.Handled) != 1 {
		t.Fatalf("report %+v, want one Released", rep)
	}
	evs := w.events(t, tenantA, evReleased)
	if len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
	e := evs[0]
	if e.WrittenBy != "core-trust" || e.Actor != "core-trust" || e.Column != "4.0" || e.Signed != "4.0" || e.ObjectRef != "dec_aa01" || e.Correlation != corr {
		t.Fatalf("the event is %+v", e)
	}
	var p contracts.RecordEventV4ExposureReleasedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4ExposureReleasedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 300, Reason: contracts.RecordEventV4ExposureReleasedPayloadReasonWATCHCLOSED, UsedMagnitude: 500, LimitMagnitude: 1000}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	if used, _ := w.used(t, w.trustA); used != 500 {
		t.Fatalf("exposure_read says used %d, want 500: the room is not free", used)
	}
	w.verifies(t, tenantA)
}

// The freed room is usable at once: a reservation that did not fit before now does.
func TestTheRoomAReleaseFreedIsUsableAtOnce(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 600)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 300)
	w.allow(t, tenantA, "dec_aa03")
	if _, err := w.meter(w.trustA, 0).Reserve(ctx(t), reserveReq("dec_aa03", 600)); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("got %v, want ErrEnvelopeExceeded before the release", err)
	}
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	if _, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA); err != nil {
		t.Fatal(err)
	}
	if res, err := w.meter(w.trustA, 0).Reserve(ctx(t), reserveReq("dec_aa03", 600)); err != nil || res.Used != 900 {
		t.Fatalf("after the release: %+v, %v; want used 900", res, err)
	}
}

// SR (docs#314), A1113: a confirmed remedy alone releases nothing; the watch must close. The Record holds the watch opened and Outcome's finding that the effect is there (FOUND), and no close:
// the driver writes nothing and the meter does not move.
func TestAConfirmedRemedyWithItsWatchStillOpenReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchOpened(t, tenantA, "dec_aa01", watch)
	w.outcomeAppends(t, w.outA, tenantA, corr, "VERIFICATION_READ", "evr_synth01", contracts.RecordEventV4EffectFindingPayload{
		FindingAnswer: contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND, Capability: "ex.cap.correct_record", TargetRef: "ex.record:rec_synth1", AsOf: t1, InFlightHorizonSeconds: 60})

	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 0 {
		t.Fatalf("report %+v, %v; want nothing handled", rep, err)
	}
	if evs := w.events(t, tenantA, evReleased, evRecorded); len(evs) != 0 {
		t.Fatalf("%d exposure events written with the watch open, want none", len(evs))
	}
	if n := w.count(t, "exposure_release"); n != 0 {
		t.Fatalf("%d release rows, want none", n)
	}
	if used, _ := w.used(t, w.trustA); used != 300 {
		t.Fatalf("used %d, want 300: nothing is released while the watch is open", used)
	}
}

// A893, A1134: a late success writes EXPOSURE_RECORDED from the incident Outcome opened, for the EXCESS of the realised magnitude over the reservation (here 400 over 300: 100), marks the
// reservation late-held in the meter and releases nothing: the room stays taken, and the meter now counts the excess.
func TestALateSuccessWritesExposureRecordedForTheExcessAndKeepsTheRoom(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 400)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")

	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil {
		t.Fatal(err)
	}
	if a := actions(rep); a[exposure.Recorded] != 1 || len(rep.Handled) != 1 {
		t.Fatalf("report %+v, want one Recorded", rep)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 0 {
		t.Fatalf("%d EXPOSURE_RELEASED events after a late success, want none", len(evs))
	}
	evs := w.events(t, tenantA, evRecorded)
	if len(evs) != 1 || evs[0].WrittenBy != "core-trust" || evs[0].Column != "4.0" || evs[0].ObjectRef != "dec_aa01" || evs[0].Correlation != corr {
		t.Fatalf("events %+v", evs)
	}
	var p contracts.RecordEventV4ExposureRecordedPayload
	decodeStrict(t, evs[0].Payload, &p)
	want := contracts.RecordEventV4ExposureRecordedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 100, UsedMagnitude: 400, LimitMagnitude: 1000, IncidentId: "inc_synth01"}
	if p != want {
		t.Fatalf("payload %+v, want %+v (the magnitude is the excess)", p, want)
	}
	if n := w.count(t, "exposure_late_success"); n != 1 {
		t.Fatalf("%d late-success rows, want 1", n)
	}
	if n := w.count(t, "exposure_excess"); n != 1 {
		t.Fatalf("%d excess rows, want 1", n)
	}
	if used, _ := w.used(t, w.trustA); used != 400 {
		t.Fatalf("used %d, want 400: the room stays taken and the excess is counted", used)
	}
	w.verifies(t, tenantA)
}

// A late success whose incident is not yet on the Record is not guessed at: nothing is written, the report says it waits, and the next run, once Outcome's INCIDENT_OPENED is there, records it.
func TestALateSuccessWaitsForItsIncidentOnTheRecord(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	d := w.driver(tenantA)
	rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || actions(rep)[exposure.AwaitingIncident] != 1 || len(rep.Handled) != 1 {
		t.Fatalf("report %+v, %v; want one AwaitingIncident", rep, err)
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 0 || w.count(t, "exposure_late_success") != 0 {
		t.Fatal("something was written before the incident was on the Record")
	}
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 450)
	rep, err = d.ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || actions(rep)[exposure.Recorded] != 1 {
		t.Fatalf("report %+v, %v; want one Recorded", rep, err)
	}
}

// A late success with no incident named, an incident that names another decision, and a unit that is not the reservation's cannot be turned into EXPOSURE_RECORDED. Each is an error, the others of
// the run are still handled, and nothing is written for it.
func TestALateSuccessThatCannotBeRecordedIsAnErrorAndWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 100)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 100)
	w.reserved(t, tenantA, w.trustA, "dec_aa03", 100)
	w.reserved(t, tenantA, w.trustA, "dec_aa04", 100)
	w.watchClosed(t, tenantA, "dec_aa01", "prw_synth01", late, "") // no incident named
	w.incidentOpened(t, tenantA, "dec_aa09", "inc_synth02", unit, 100)
	w.watchClosed(t, tenantA, "dec_aa02", "prw_synth02", late, "inc_synth02") // the incident is another decision's
	w.incidentOpened(t, tenantA, "dec_aa03", "inc_synth03", "ex.unit.other", 100)
	w.watchClosed(t, tenantA, "dec_aa03", "prw_synth03", late, "inc_synth03") // another unit
	w.watchClosed(t, tenantA, "dec_aa04", "prw_synth04", noLate, "")          // a good one in the same run

	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if !errors.Is(err, exposure.ErrIncomplete) || !errors.Is(err, exposure.ErrUnitMismatch) {
		t.Fatalf("got %v, want ErrIncomplete and ErrUnitMismatch", err)
	}
	if a := actions(rep); a[exposure.Released] != 1 || a[exposure.Recorded] != 0 {
		t.Fatalf("report %+v, want the good watch released and no late success recorded", rep)
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 0 {
		t.Fatalf("%d EXPOSURE_RECORDED events, want none", len(evs))
	}
	if n := w.count(t, "exposure_late_success"); n != 0 {
		t.Fatalf("%d late-success rows, want none", n)
	}
}

// INV-21: the same Outcome event handled twice writes nothing twice, whether it released or recorded.
func TestAReplayOfTheSameWatchEventsWritesNothingTwice(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 200)
	w.watchClosed(t, tenantA, "dec_aa01", "prw_synth01", noLate, "")
	w.incidentOpened(t, tenantA, "dec_aa02", "inc_synth01", unit, 250)
	w.watchClosed(t, tenantA, "dec_aa02", "prw_synth02", late, "inc_synth01")
	d := w.driver(tenantA)
	if _, err := d.ProcessWatchClosed(ctx(t), tenantA); err != nil {
		t.Fatal(err)
	}
	before := len(w.events(t, tenantA, evReserved, evReleased, evRecorded))
	for i := 0; i < 2; i++ {
		rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
		if err != nil {
			t.Fatal(err)
		}
		if a := actions(rep); a[exposure.AlreadyHandled] != 2 || len(rep.Handled) != 2 {
			t.Fatalf("replay %d: report %+v, want both AlreadyHandled", i, rep)
		}
	}
	if after := len(w.events(t, tenantA, evReserved, evReleased, evRecorded)); after != before {
		t.Fatalf("%d exposure events after the replays, %d before: a replay wrote something", after, before)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RECORDED events, want 1", len(evs))
	}
}

// INV-21 under a lost race: another run released the decision between this run's read of the Record and its release. The database counts the release once, and the Record holds one event.
func TestARaceThatReleasedTheDecisionFirstWritesNoSecondEvent(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	stale := staleRows{inner: exposure.PoolRows{Pool: w.readA}}
	d := exposure.Driver{Rows: &stale, Meter: w.meter(w.trustA, 0)}
	if _, err := d.ProcessWatchClosed(ctx(t), tenantA); err != nil { // the first run reads the Record and releases
		t.Fatal(err)
	}
	rep, err := d.ProcessWatchClosed(ctx(t), tenantA) // the second run reads the Record as it was before the release
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.AlreadyHandled {
		t.Fatalf("report %+v, want the release counted once and AlreadyHandled", rep)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want exactly 1", len(evs))
	}
}

// staleRows serves the first read of the Record again for every later one: a run that read the Record before another run wrote to it.
type staleRows struct {
	inner exposure.PoolRows
	rows  []chain.Row
	have  bool
}

func (s *staleRows) Rows(c context.Context, tenantID string) ([]chain.Row, error) {
	if !s.have {
		rows, err := s.inner.Rows(c, tenantID)
		if err != nil {
			return nil, err
		}
		s.rows, s.have = rows, true
	}
	return s.rows, nil
}

func chainEvent(tenant, emitter, eventType, objectRef string, payload any) chain.Event {
	return chain.Event{TenantID: tenant, CorrelationID: corr, WrittenBy: emitter, Actor: emitter, EventType: eventType, ObjectRef: objectRef, Payload: payload}
}

// INV-12, REQ-SEC-004: another tenant's closed watch is ignored. The Record read is the login's own, so tenant B's events are never in tenant A's rows, and a run for tenant A changes nothing of B's.
func TestAnotherTenantsClosedWatchIsIgnored(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.envelope(t, tenantB, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantB, w.trustB, "dec_bb01", 400)
	w.watchClosed(t, tenantB, "dec_bb01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 0 {
		t.Fatalf("report %+v, %v; want nothing handled for tenant A", rep, err)
	}
	if evs := w.events(t, tenantB, evReleased); len(evs) != 0 {
		t.Fatal("tenant B's release was written by a run for tenant A")
	}
	if used, _ := w.used(t, w.trustB); used != 400 {
		t.Fatalf("tenant B's meter reads %d, want 400", used)
	}
	// A run that names tenant B on tenant A's login reads tenant A's chain, which does not verify as B's: an error, and nothing written.
	if _, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantB); err == nil {
		t.Fatal("a run for tenant B on tenant A's login was accepted")
	}
	if evs := w.events(t, tenantB, evReleased); len(evs) != 0 {
		t.Fatal("tenant B's release was written through tenant A's login")
	}
	// Tenant B's own run, on its own login, handles its own watch.
	rep, err = w.driver(tenantB).ProcessWatchClosed(ctx(t), tenantB)
	if err != nil || actions(rep)[exposure.Released] != 1 {
		t.Fatalf("tenant B's own run: %+v, %v", rep, err)
	}
	if used, _ := w.used(t, w.trustA); used != 300 {
		t.Fatalf("tenant A's meter reads %d, want 300", used)
	}
}

// INV-11, AGENT-22: Trust acts on Outcome's events, written by Outcome. A POST_REMEDY_WATCH_CLOSED that another emitter wrote is no close of Outcome's: Trust ignores it.
func TestAWatchClosedThatCoreOutcomeDidNotWriteIsIgnored(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	// core-trust's own login appends an event of the type Outcome owns: the Record accepts the type, and the emitter says who wrote it.
	c := ctx(t)
	tx, err := w.trustA.Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.appender.Append(c, tx, chainEvent(tenantA, "core-trust", "POST_REMEDY_WATCH_CLOSED", watch, contracts.RecordEventV4PostRemedyWatchClosedPayload{
		PostRemedyWatchId: watch, DecisionId: "dec_aa01", SlotKey: slot, ClosedAt: t1, Result: noLate})); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 0 {
		t.Fatalf("report %+v, %v; want nothing handled", rep, err)
	}
	if used, _ := w.used(t, w.trustA); used != 300 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("Trust released on an event Outcome did not write")
	}
}

// A watch for a decision that holds no reservation (a remedy under no envelope reserves nothing, A893) is reported and nothing is written.
func TestAWatchClosedForADecisionWithNoReservationWritesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.NoReservation {
		t.Fatalf("report %+v, %v; want one NoReservation", rep, err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 0 {
		t.Fatalf("%d events, want none", len(evs))
	}
}

// A watch that closed with no late success, after a late success was recorded for the same decision, contradicts the Record: the database refuses (23X04), the driver returns the typed error,
// and nothing is released or written (escalated, not absorbed).
func TestAWatchClosedWithNoLateSuccessAfterALateSuccessIsRefused(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	if _, err := w.meter(w.trustA, 0).RecordLate(ctx(t), exposure.LateRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", IncidentID: "inc_synth01", Unit: unit, Magnitude: 300}); err != nil {
		t.Fatal(err)
	}
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	if _, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA); !errors.Is(err, exposure.ErrLateSuccessRecorded) {
		t.Fatalf("got %v, want ErrLateSuccessRecorded", err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 0 || w.count(t, "exposure_release") != 0 {
		t.Fatal("the room was released after a late success")
	}
}

// A close event that is not the contract's payload (an unknown member, a late success with no result, a no-late-success that names an incident) is an error for that event and releases nothing;
// the rest of the run is handled.
func TestAMalformedWatchClosedIsAnErrorAndReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 100)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 100)
	w.outcomeAppends(t, w.outA, tenantA, corr, "POST_REMEDY_WATCH_CLOSED", "prw_synth01", map[string]any{
		"post_remedy_watch_id": "prw_synth01", "decision_id": "dec_aa01", "slot_key": slot, "closed_at": t1, "result": "NO_LATE_SUCCESS", "free_text": "x"})
	w.watchClosed(t, tenantA, "dec_aa02", "prw_synth02", noLate, "inc_synth09") // NO_LATE_SUCCESS may not name an incident
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if !errors.Is(err, exposure.ErrMalformedEvent) || len(rep.Handled) != 0 {
		t.Fatalf("got %+v, %v; want ErrMalformedEvent and nothing handled", rep, err)
	}
	if used, _ := w.used(t, w.trustA); used != 200 {
		t.Fatalf("used %d, want 200", used)
	}
}

// A893: a reservation released because the remedy was undone is handled: the close of its watch afterwards is read from the Record as already handled, not as a second release for another reason.
func TestAWatchClosedAfterTheRemedyWasUndoneIsAlreadyHandled(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.RemedyUndone}); err != nil {
		t.Fatal(err)
	}
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.AlreadyHandled {
		t.Fatalf("report %+v, %v; want AlreadyHandled", rep, err)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 1 {
		t.Fatalf("%d EXPOSURE_RELEASED events, want 1", len(evs))
	}
}

// INV-11: the incident a late success rests on is Outcome's: an INCIDENT_OPENED another emitter wrote is not read. The close waits for the real one, and nothing is recorded from the forged one.
func TestAnIncidentThatCoreOutcomeDidNotWriteIsNotRead(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	c := ctx(t)
	tx, err := w.trustA.Begin(c)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.appender.Append(c, tx, chainEvent(tenantA, "core-trust", "INCIDENT_OPENED", "inc_synth01", contracts.RecordEventV4IncidentOpenedPayload{
		IncidentId: "inc_synth01", DecisionId: "dec_aa01", SlotKey: slot, Unit: unit, Magnitude: 300, OpenedAt: t1, Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS})); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	w.watchClosed(t, tenantA, "dec_aa01", watch, late, "inc_synth01")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.AwaitingIncident {
		t.Fatalf("report %+v, %v; want AwaitingIncident", rep, err)
	}
	if evs := w.events(t, tenantA, evRecorded); len(evs) != 0 || w.count(t, "exposure_late_success") != 0 {
		t.Fatal("a late success was recorded from an incident Outcome did not write")
	}
}
