package exposure_test

// TRU-17, A1129 (SR's bug, blocking; REQ-TRU-014, REQ-AUD-001; INV-32, INV-37, INV-11, INV-21): Trust's driver never releases a reservation for a close with no late success while the verified Record
// holds an INCIDENT_OPENED (core-outcome) for the decision. It re-reads the tenant's verified Record rows in ITS OWN transaction, the one that calls exposure_release, after it holds the Record's
// chain head, so that no incident can be appended between the read and the release (A1113: the incident is read from the Record, never from an Outcome table). SYNTHETIC data only.

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// hookRows serves the Record as it is and runs `after` once, right after the first read: the moment between a run's first read of the Record and its release.
type hookRows struct {
	inner exposure.RecordRows
	after func()
	mu    sync.Mutex
	calls int
	fail  func(call int) error
}

func (h *hookRows) Rows(c context.Context, tenantID string) ([]chain.Row, error) {
	h.mu.Lock()
	h.calls++
	call := h.calls
	h.mu.Unlock()
	if h.fail != nil {
		if err := h.fail(call); err != nil {
			return nil, err
		}
	}
	rows, err := h.inner.Rows(c, tenantID)
	if call == 1 && h.after != nil {
		h.after()
	}
	return rows, err
}

func (h *hookRows) reads() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.calls
}

// A close with no late success that the Record contradicts (a forged or mistaken close while an incident exists): nothing is released, no EXPOSURE_RELEASED is written, the skip reason is
// INCIDENT_ON_WATCH and the late success is recorded instead (A1134: the excess over the reservation, 100 here).
func TestAWatchClosedWithNoLateSuccessReleasesNothingWhenTheRecordHoldsAnIncident(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 400)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "") // the mistaken close: the Record holds an incident of this decision

	d := w.driver(tenantA)
	rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
	if !errors.Is(err, exposure.ErrIncidentOnWatch) {
		t.Fatalf("got %v, want ErrIncidentOnWatch: the contradiction is escalated, not absorbed", err)
	}
	if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.IncidentOnWatch {
		t.Fatalf("report %+v, want one IncidentOnWatch", rep)
	}
	if evs := w.events(t, tenantA, evReleased); len(evs) != 0 || w.count(t, "exposure_release") != 0 {
		t.Fatal("the room was released while an incident exists on the Record")
	}
	if used, _ := w.used(t, w.trustA); used != 400 {
		t.Fatalf("used %d, want 400: the room stays taken and the excess is counted", used)
	}
	evs := w.events(t, tenantA, evRecorded)
	if len(evs) != 1 || rep.Handled[0].ExposureEventID != evs[0].ID {
		t.Fatalf("EXPOSURE_RECORDED events %+v, report %+v: the late success is recorded instead", evs, rep)
	}
	var p contracts.RecordEventV4ExposureRecordedPayload
	decodeStrict(t, evs[0].Payload, &p)
	want := contracts.RecordEventV4ExposureRecordedPayload{DecisionId: "dec_aa01", Unit: unit, Magnitude: 100, UsedMagnitude: 400, LimitMagnitude: 1000, IncidentId: "inc_synth01"}
	if p != want {
		t.Fatalf("payload %+v, want %+v", p, want)
	}
	// A1159, INV-21: ErrIncidentOnWatch is recorded once for the watch; the next runs skip it, say so, and write nothing more
	before := len(w.events(t, tenantA, evReserved, evReleased, evRecorded))
	for run := 2; run <= 3; run++ {
		rep2, err := d.ProcessWatchClosed(ctx(t), tenantA)
		if err != nil {
			t.Fatalf("run %d: got %v, want no error: the refusal was recorded once and the watch is skipped", run, err)
		}
		if len(rep2.Handled) != 1 || rep2.Handled[0].Action != exposure.AlreadyHandled {
			t.Fatalf("run %d: report %+v, want the watch skipped as AlreadyHandled", run, rep2)
		}
	}
	if after := len(w.events(t, tenantA, evReserved, evReleased, evRecorded)); after != before {
		t.Fatalf("%d exposure events after the second run, %d before", after, before)
	}
	w.verifies(t, tenantA)
}

// The realised magnitude of the incident is within the reservation: the late success only marks the reservation late-held, and the database refuses the release too (23X04).
func TestAnIncidentWithinTheReservationStillBlocksTheReleaseOfAMistakenClose(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if !errors.Is(err, exposure.ErrIncidentOnWatch) || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.IncidentOnWatch {
		t.Fatalf("got %+v, %v; want IncidentOnWatch", rep, err)
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room was released")
	}
	if n := w.count(t, "exposure_late_success"); n != 1 {
		t.Fatalf("%d late-success rows, want 1", n)
	}
	if _, err := w.meter(w.trustA, 0).Release(ctx(t), exposure.ReleaseRequest{TenantID: tenantA, CorrelationID: corr, DecisionID: "dec_aa01", Reason: exposure.WatchClosed}); !errors.Is(err, exposure.ErrLateSuccessRecorded) {
		t.Fatalf("a direct release after the late success: got %v, want ErrLateSuccessRecorded", err)
	}
	// A1159: the incident is within the reservation, so no event marks it; the next run still skips the watch and does not raise the refusal again
	for run := 2; run <= 3; run++ {
		rep2, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
		if err != nil || len(rep2.Handled) != 1 || rep2.Handled[0].Action != exposure.AlreadyHandled {
			t.Fatalf("run %d: %+v, %v; want the watch skipped as AlreadyHandled with no error", run, rep2, err)
		}
	}
}

// A1129, the race: the incident appears on the Record between the first read of the run and the release. The driver re-reads the Record in the release transaction and still releases nothing.
func TestAnIncidentThatAppearsBetweenTheFirstReadAndTheReleaseStillReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	hook := &hookRows{inner: exposure.PoolRows{Pool: w.readA}, after: func() {
		w.incidentOpened(t, tenantA, "dec_aa01", "inc_synth01", unit, 450) // Outcome's transaction commits after the driver's first read
	}}
	d := exposure.Driver{Rows: hook, Meter: w.meter(w.trustA, 0)}
	rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
	if !errors.Is(err, exposure.ErrIncidentOnWatch) {
		t.Fatalf("got %v, want ErrIncidentOnWatch", err)
	}
	if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.IncidentOnWatch {
		t.Fatalf("report %+v, want one IncidentOnWatch", rep)
	}
	if hook.reads() < 2 {
		t.Fatalf("the Record was read %d time(s): the release transaction must read it again", hook.reads())
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room was released although the incident was on the Record at the release")
	}
	if used, _ := w.used(t, w.trustA); used != 450 {
		t.Fatalf("used %d, want 450 (300 reserved and the excess of 150)", used)
	}
}

// A1129 with two real concurrent transactions: Outcome's transaction holds the Record's chain head and has appended INCIDENT_OPENED but not committed; the driver's first read of the Record does
// not see it; its release transaction waits for the head; Outcome commits; the driver's re-read, which it makes while it holds the head, sees the incident and releases nothing.
func TestAnIncidentOfAConcurrentTransactionIsSeenByTheReleaseTransaction(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")

	c := ctx(t)
	otx, err := w.outA.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.appender.Append(c, otx, chainEvent(tenantA, "core-outcome", "INCIDENT_OPENED", "inc_synth01", contracts.RecordEventV4IncidentOpenedPayload{
		IncidentId: "inc_synth01", DecisionId: "dec_aa01", SlotKey: slot, Unit: unit, Magnitude: 450, OpenedAt: t1, Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS})); err != nil {
		t.Fatal(err)
	}
	type answer struct {
		rep exposure.Report
		err error
	}
	done := make(chan answer, 1)
	go func() {
		rep, err := w.driver(tenantA).ProcessWatchClosed(c, tenantA)
		done <- answer{rep, err}
	}()
	waitForALockWaiter(t, w)
	select {
	case a := <-done:
		_ = otx.Rollback(c)
		t.Fatalf("the driver finished (%+v, %v) while Outcome's transaction held the Record's head", a.rep, a.err)
	default:
	}
	if err := otx.Commit(c); err != nil {
		t.Fatal(err)
	}
	select {
	case a := <-done:
		if !errors.Is(a.err, exposure.ErrIncidentOnWatch) || len(a.rep.Handled) != 1 || a.rep.Handled[0].Action != exposure.IncidentOnWatch {
			t.Fatalf("driver: %+v, %v; want IncidentOnWatch", a.rep, a.err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the driver did not finish after Outcome committed")
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room was released although Outcome's incident committed before the release")
	}
	w.verifies(t, tenantA)
}

// waitForALockWaiter returns once a backend of the test database waits for a lock (the driver's release transaction, waiting for the head), or fails after a bound.
func waitForALockWaiter(t *testing.T, w *world) {
	t.Helper()
	bound, cancel := context.WithTimeout(ctx(t), 20*time.Second)
	defer cancel()
	for bound.Err() == nil {
		var n int
		if err := w.admin.QueryRow(bound, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("no transaction waited for a lock: the release transaction did not take the Record's head before it read")
}

// INV-11: an INCIDENT_OPENED that another emitter wrote is no incident of Outcome's: the re-check ignores it, as the first read does, and the release goes ahead.
func TestAnIncidentThatCoreOutcomeDidNotWriteDoesNotBlockTheRelease(t *testing.T) {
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
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.Released {
		t.Fatalf("report %+v, %v; want one Released", rep, err)
	}
}

// An incident of another decision is no reason to keep this decision's room.
func TestAnIncidentOfAnotherDecisionDoesNotBlockTheRelease(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.reserved(t, tenantA, w.trustA, "dec_aa02", 200)
	w.incidentOpened(t, tenantA, "dec_aa02", "inc_synth01", unit, 200)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	rep, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.Released || rep.Handled[0].DecisionID != "dec_aa01" {
		t.Fatalf("report %+v, %v; want dec_aa01 released", rep, err)
	}
}

// Fail closed: when the release transaction cannot read the Record (or the Record does not verify), nothing is released and nothing is written.
func TestAReleaseTransactionThatCannotReadTheRecordReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	hook := &hookRows{inner: exposure.PoolRows{Pool: w.readA}, fail: func(call int) error {
		if call > 1 {
			return exposure.ErrUnreadableRecord
		}
		return nil
	}}
	d := exposure.Driver{Rows: hook, Meter: w.meter(w.trustA, 0)}
	if _, err := d.ProcessWatchClosed(ctx(t), tenantA); !errors.Is(err, exposure.ErrUnreadableRecord) {
		t.Fatalf("got %v, want ErrUnreadableRecord", err)
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room was released without a re-read of the Record")
	}
	if used, _ := w.used(t, w.trustA); used != 300 {
		t.Fatalf("used %d, want 300", used)
	}
}

// Fail closed: an INCIDENT_OPENED of core-outcome that is not the contract's payload may be this decision's, so no release rests on a read that holds one. Nothing is released.
func TestAnUnreadableIncidentOfCoreOutcomeReleasesNothing(t *testing.T) {
	w := newWorld(t)
	w.envelope(t, tenantA, unit, 1000)
	w.reserved(t, tenantA, w.trustA, "dec_aa01", 300)
	w.outcomeAppends(t, w.outA, tenantA, corr, "INCIDENT_OPENED", "inc_synth01", map[string]any{"incident_id": "inc_synth01", "decision_id": "dec_aa01", "free_text": "x"})
	w.watchClosed(t, tenantA, "dec_aa01", watch, noLate, "")
	if _, err := w.driver(tenantA).ProcessWatchClosed(ctx(t), tenantA); !errors.Is(err, exposure.ErrMalformedEvent) {
		t.Fatalf("got %v, want ErrMalformedEvent", err)
	}
	if w.count(t, "exposure_release") != 0 || len(w.events(t, tenantA, evReleased)) != 0 {
		t.Fatal("the room was released on a Record that holds an unreadable incident of Outcome")
	}
}
