package exposuree2e_test

// TRU-17, A1138 (REQ-TRU-014, REQ-VER-007, REQ-AUD-001; INV-37, INV-11, INV-32, INV-21): Outcome's events lead Trust's driver to release or keep the room of a reservation, through the Record only. Each
// scenario starts from a real reservation made through Trust's Meter for the remedy's decision (EXPOSURE_RESERVED as core-trust), lets Outcome's real writers write what they write with Outcome's own
// login, lets Trust's Driver read the verified Record with its own login, and then asserts three things: the Record's events in chain order with their emitters (and that the chain verifies), the meter
// as Trust's login reads it, and the tables' rows as their owners read them. Every fault is a real refusal of the database or a real race; no failure mode is mocked. SYNTHETIC data only.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/effectfinding"
	"github.com/Noemai-org/noema/services/core/outcome/effectverify"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/outcome/store"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// refusedBy reports whether err is the database's refusal with the SQLSTATE class (the first two characters), and returns the refusal.
func refusedBy(err error, class string) (*pgconn.PgError, bool) {
	var pe *pgconn.PgError
	if errors.As(err, &pe) && len(pe.Code) >= 2 && pe.Code[:2] == class {
		return pe, true
	}
	return nil, false
}

// noEvent asserts the Record holds no event of the type.
func noEvent(t testing.TB, events []rec, typ string) {
	t.Helper()
	if got := of(events, typ); len(got) != 0 {
		t.Fatalf("the Record holds %d %s, want none", len(got), typ)
	}
}

// A893, A1130, A1138; REQ-TRU-014, REQ-VER-007; INV-37, INV-11: no late success. Outcome opens the watch (its first read of the original finds nothing), the window ends, Outcome closes the watch with
// NO_LATE_SUCCESS; Trust's Driver reads that close from the Record and releases the reservation. The room is usable again, and a replay of the driver writes nothing.
func TestA1138NoLateSuccessReleasesTheRoomThroughTheRecordOnly(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1, false)
	if res := w.mustReserve(t, r.dec, 300); res.Used != 300 || res.Limit != envelope {
		t.Fatalf("reservation: %+v", res)
	}
	opened := w.open(t, r)
	if opened.Replayed || opened.Closed != nil || opened.WatchID == "" {
		t.Fatalf("open: %+v: a first read that finds nothing leaves the watch open", opened)
	}
	if row := w.watch(t, opened.WatchID); row.State != "OPEN" || row.Epoch != 2 || row.Slot != r.slot {
		t.Fatalf("the watch as Outcome reads it: %+v", row)
	}

	// before the window ends: Outcome refuses the close, Trust's Driver finds no close on the Record, nothing is released
	if _, err := w.writer().CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: opened.WatchID}); !errors.Is(err, postremedy.ErrWindowOpen) {
		t.Fatalf("a close inside the window: %v, want ErrWindowOpen", err)
	}
	if rep, err := w.driver().ProcessWatchClosed(ctx(t), tenantA); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("the Driver with no close on the Record: %+v %v", rep, err)
	}
	w.allow(t, "dec_big1")
	if _, err := w.reserve(t, "dec_big1", 800); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("a reservation of 800 while 300 are held: %v, want ErrEnvelopeExceeded", err)
	}

	w.clk.Advance(time.Duration(windowSecs+1) * time.Second)
	closed, err := w.writer().CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: opened.WatchID})
	if err != nil || closed.Result != postremedy.NoLateSuccess || closed.Replayed || closed.IncidentID != "" {
		t.Fatalf("close: %+v %v", closed, err)
	}

	rep, err := w.driver().ProcessWatchClosed(ctx(t), tenantA)
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.Released || rep.Handled[0].DecisionID != r.dec {
		t.Fatalf("the Driver: %+v %v, want one Released", rep, err)
	}
	if used, limit := w.meterRead(t); used != 0 || limit != envelope {
		t.Fatalf("meter used %d of %d, want 0 of %d: the room is free", used, limit, envelope)
	}
	if res, err := w.reserve(t, "dec_big1", 800); err != nil || res.Used != 800 {
		t.Fatalf("a reservation of 800 after the release: %+v %v, want it admitted", res, err)
	}

	events := w.chainIs(t,
		trustStep("EXPOSURE_RESERVED"),
		outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("POST_REMEDY_WATCH_CLOSED"),
		trustStep("EXPOSURE_RELEASED"), trustStep("EXPOSURE_RESERVED"))
	if wc := decode[contracts.RecordEventV4PostRemedyWatchClosedPayload](t, events[3]); wc.Result != contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS || wc.IncidentId != nil ||
		wc.EvidenceHash != nil || string(wc.DecisionId) != r.dec {
		t.Fatalf("the close: %+v", wc)
	}
	rel := decode[contracts.RecordEventV4ExposureReleasedPayload](t, events[4])
	if string(rel.DecisionId) != r.dec || rel.Reason != contracts.RecordEventV4ExposureReleasedPayloadReasonWATCHCLOSED || rel.Magnitude != 300 || rel.UsedMagnitude != 0 || rel.LimitMagnitude != envelope ||
		string(rel.Unit) != unit || events[4].Object != r.dec || rep.Handled[0].ExposureEventID != events[4].ID {
		t.Fatalf("the release: %+v on %+v", rel, events[4])
	}
	if events[3].Object != opened.WatchID || events[3].ID != closed.EventID {
		t.Fatalf("the close event %+v is not the close Outcome returned %+v", events[3], closed)
	}

	// the tables as their owners read them
	if row := w.watch(t, opened.WatchID); row.State != "CLOSED" || row.Result != "NO_LATE_SUCCESS" || row.Incident != "" || row.Evidence != "" || row.ClosedEvent != events[3].ID {
		t.Fatalf("the watch as Outcome reads it: %+v", row)
	}
	if n := w.countIncidents(t); n != 0 {
		t.Fatalf("%d incidents", n)
	}
	if tr := w.trustRows(t); tr.Entries[r.dec] != 300 || tr.Releases[r.dec] != "WATCH_CLOSED" || len(tr.LateHeld) != 0 || len(tr.Excess) != 0 {
		t.Fatalf("Trust's rows: %+v", tr)
	}
}

// A893, A1129, A1131, A1133, A1134, A1138; REQ-TRU-014, REQ-VER-007; INV-37, INV-32: a late success after the watch opened. Outcome opens the incident and closes the watch with LATE_SUCCESS, naming the
// incident and the evidence hash of its proof; Trust releases NOTHING. A realised magnitude over the reservation is recorded as EXPOSURE_RECORDED for the difference and the meter stands over its
// cap, which refuses a new reservation (A1134); one that equals the reservation is recorded as held late and the room stays taken.
func TestA1138ALateSuccessAfterTheWatchOpenedReleasesNothingAndRecordsTheExcess(t *testing.T) {
	for _, c := range []struct {
		name     string
		realised int64
		excess   int64
		action   exposure.Action
		used     int64
		overCap  bool
	}{
		{"the realised magnitude is larger than the reservation", 450, 150, exposure.Recorded, 1050, true},
		{"the realised magnitude equals the reservation", 300, 0, exposure.LateHeld, 900, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld(t)
			r := w.remedy(t, 2, false)
			w.mustReserve(t, r.dec, 300)
			w.allow(t, "dec_other1")
			if res := w.mustReserve(t, "dec_other1", 600); res.Used != 900 {
				t.Fatalf("a second reservation: %+v", res)
			}
			opened := w.open(t, r)

			// the original lands late, while the watch is open: Outcome reads it, opens the incident and closes the watch on it
			w.clk.Advance(time.Minute)
			readID := "evr_late2"
			readEvent := w.lateRead(t, readID)
			closed, err := w.writer().CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: opened.WatchID,
				Late: &postremedy.LateSuccess{FindingID: readID, FindingEventID: readEvent, Unit: unit, Magnitude: c.realised}})
			if err != nil || closed.Result != postremedy.LateSuccessed || closed.IncidentID == "" || closed.EvidenceHash == "" {
				t.Fatalf("close: %+v %v", closed, err)
			}

			d := w.driver()
			rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
			if err != nil || len(rep.Handled) != 1 || rep.Handled[0].Action != c.action || rep.Handled[0].DecisionID != r.dec {
				t.Fatalf("the Driver: %+v %v, want one %s", rep, err, c.action)
			}

			want := []step{trustStep("EXPOSURE_RESERVED"), trustStep("EXPOSURE_RESERVED"),
				outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED")}
			if c.excess > 0 {
				want = append(want, trustStep("EXPOSURE_RECORDED"))
			}
			events := w.chainIs(t, want...)
			noEvent(t, events, "EXPOSURE_RELEASED")
			inc := decode[contracts.RecordEventV4IncidentOpenedPayload](t, events[5])
			if string(inc.IncidentId) != closed.IncidentID || string(inc.DecisionId) != r.dec || string(inc.Unit) != unit || inc.Magnitude != c.realised ||
				inc.Kind != contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS {
				t.Fatalf("INCIDENT_OPENED carries the FULL realised magnitude: %+v", inc)
			}
			wc := decode[contracts.RecordEventV4PostRemedyWatchClosedPayload](t, events[6])
			if wc.Result != contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS || wc.IncidentId == nil || string(*wc.IncidentId) != closed.IncidentID ||
				wc.EvidenceHash == nil || string(*wc.EvidenceHash) != closed.EvidenceHash {
				t.Fatalf("the close: %+v, want LATE_SUCCESS naming incident %s and evidence %s", wc, closed.IncidentID, closed.EvidenceHash)
			}
			// the evidence is the payload hash of the read the proof rests on, which is on the Record (A1133)
			var readHash string
			if err := w.audit.QueryRow(ctx(t), `SELECT payload_hash FROM record_read_chain_t() WHERE event_id = $1`, readEvent).Scan(&readHash); err != nil || readHash != closed.EvidenceHash {
				t.Fatalf("evidence hash %s, the read's payload hash is %q (%v)", closed.EvidenceHash, readHash, err)
			}
			if c.excess > 0 {
				rc := decode[contracts.RecordEventV4ExposureRecordedPayload](t, events[7])
				if string(rc.DecisionId) != r.dec || string(rc.IncidentId) != closed.IncidentID || rc.Magnitude != c.excess || rc.UsedMagnitude != c.used || rc.LimitMagnitude != envelope ||
					string(rc.Unit) != unit || rep.Handled[0].ExposureEventID != events[7].ID {
					t.Fatalf("EXPOSURE_RECORDED carries the EXCESS: %+v", rc)
				}
			}

			// the meter: nothing released; over its cap in the first case, and a new reservation is refused (A1134); at 900 in the second, where 101 is refused because the 300 is still taken
			used, limit := w.meterRead(t)
			if used != c.used || limit != envelope || (used > limit) != c.overCap {
				t.Fatalf("meter used %d of %d, want %d (over cap: %v)", used, limit, c.used, c.overCap)
			}
			w.allow(t, "dec_new2")
			probe := int64(101)
			if c.overCap {
				probe = 1
			}
			if _, err := w.reserve(t, "dec_new2", probe); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
				t.Fatalf("a reservation of %d: %v, want ErrEnvelopeExceeded: the room of the late-succeeded remedy stays taken", probe, err)
			}

			// the tables as their owners read them
			if row := w.watch(t, opened.WatchID); row.State != "CLOSED" || row.Result != "LATE_SUCCESS" || row.Incident != closed.IncidentID || row.Evidence != closed.EvidenceHash || row.ClosedEvent != events[6].ID {
				t.Fatalf("the watch as Outcome reads it: %+v", row)
			}
			if row := w.incident(t, closed.IncidentID); row.Decision != r.dec || row.Unit != unit || row.Magnitude != c.realised || row.Kind != "LATE_SUCCESS" || row.State != "OPEN" || row.OpenedEvent != events[5].ID {
				t.Fatalf("the incident as Outcome reads it: %+v", row)
			}
			tr := w.trustRows(t)
			if _, released := tr.Releases[r.dec]; released || len(tr.Releases) != 0 || tr.Entries[r.dec] != 300 || !tr.LateHeld[r.dec] {
				t.Fatalf("Trust's rows: %+v: the reservation is held late and never released", tr)
			}
			if c.excess > 0 && tr.Excess[closed.IncidentID] != c.excess || c.excess == 0 && len(tr.Excess) != 0 {
				t.Fatalf("Trust's excess rows: %+v, want %d", tr.Excess, c.excess)
			}
		})
	}
}

// foundBy is the find_effect port of a remedy that is found: the effect of the remedy's own command exists. It is the connector's answer as data (a world in which the remedy's write landed), not a
// faked failure.
type foundBy struct{}

func (foundBy) FindEffect(_ context.Context, _ effectfinding.Query) (effectfinding.Answer, error) {
	return effectfinding.Answer{Kind: effectverify.Found, Effect: &effectfinding.Effect{Command: command, EffectRef: "eff_synth1", AppliedAt: clock.System{}.Now()}}, nil
}

// findingRig is Outcome's A985 path on the remedy's slot: the finding store (with the post-remedy writer as its watch opener, sharing its pool and appender) and the finding writer over it.
func (w *world) findingRig(t *testing.T) *effectfinding.Writer {
	t.Helper()
	fs := &store.FindingStore{Pool: w.out, Reader: w.outRead, Rec: w.outRec, RollbackTimeout: 5 * time.Second, Watcher: w.writer()}
	fw, err := effectfinding.New(effectfinding.Config{Clock: w.clk, Reader: foundBy{}, Store: fs})
	if err != nil {
		t.Fatal(err)
	}
	return fw
}

// findingRequest is the A985 read of the remedy's own write, which asks for the remedy's watch to open if the read makes the remedy ACHIEVED (A1132, A1147). The watch's first read of the original
// is the caller's.
func (w *world) findingRequest(r remedy, readID string, first *postremedy.FirstRead) effectfinding.Request {
	now := w.clk.Now()
	rw := &verifier.RemedyWatch{DecisionID: r.dec, SlotKey: r.slot, SlotEpoch: 2, GrantID: r.grant2, OpensAt: now, WindowSeconds: i64(windowSecs)}
	rw.FirstRead = &verifier.OriginalRead{CorrelationID: first.CorrelationID, Answer: first.Answer, Capability: first.Capability, TargetRef: first.TargetRef, AsOf: first.AsOf,
		InFlightHorizonSeconds: first.InFlightHorizonSeconds, Unit: first.Unit, Magnitude: first.Magnitude}
	return effectfinding.Request{TenantID: tenantA, CorrelationID: corr, ReadID: readID, Capability: capability, TargetRef: targetRef, SubjectRef: targetRef,
		IdempotencyKey: "idk_v1_0000000000000000000000000000000000000000000000000000000000000001", ExpectedCommand: command, SlotKey: r.slot, SlotEpoch: 2,
		DispatchedAt: now.Add(-10 * time.Minute), SettleWindowSeconds: i64(30), InFlightHorizonSeconds: i64(60), WatchDeadline: now.Add(time.Hour), RemedyWatch: rw}
}

// A1147 (a), A1132, A1133, A1129, A1134, A1138; REQ-TRU-014, REQ-VER-007; INV-37, INV-32: the original's late success happened BEFORE the watch opens. The remedy is UNKNOWN; it reaches ACHIEVED late
// through the A985 effect finding (UNKNOWN to APPLIED), and Outcome opens the watch in that transaction. The watch's first read of the original finds it: the incident and the LATE_SUCCESS close are
// written in the opening transaction, so the Record never holds a NO_LATE_SUCCESS close of it. Trust's Driver, run twice, never releases.
func TestA1147aTheOriginalsLateSuccessBeforeTheWatchOpensIsCaughtAtOnceAndTrustNeverReleases(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 3, true)
	if s := w.slotState(t, r, 2); s != "UNKNOWN" {
		t.Fatalf("the remedy's slot is %s, want UNKNOWN", s)
	}
	w.mustReserve(t, r.dec, 300)

	req := w.findingRequest(r, "evr_remedy3", w.firstRead(postremedy.AnswerFound, unit, 400))
	req.SlotWasUnknown = true // the caller read the remedy's slot as UNKNOWN (A1167)
	res, err := w.findingRig(t).Record(ctx(t), req)
	if err != nil || res.Verdict != verifier.Achieved || res.Answer != effectverify.Found || res.Replayed {
		t.Fatalf("the A985 finding: %+v %v, want an ACHIEVED verdict on a FOUND finding", res, err)
	}
	// A1167 (the only assertion edited, A1138): the finding writer settles the UNKNOWN remedy slot to APPLIED in the finding's own transaction, because the finding is EFFECT_CONFIRMED. Before A1167 nothing
	// called effect_slot_settle on this path and this line asserted that the slot was not APPLIED.
	if s := w.slotState(t, r, 2); s != "APPLIED" {
		t.Fatalf("the remedy's slot is %s after EFFECT_CONFIRMED, want APPLIED", s)
	}
	var found int
	if err := w.admin.QueryRow(ctx(t), `SELECT count(*) FROM effect_slot_finding WHERE tenant_id = $1 AND slot_key = $2 AND slot_epoch = 2 AND effect_state = 'EFFECT_CONFIRMED'`, tenantA, r.slot).Scan(&found); err != nil || found != 1 {
		t.Fatalf("%d EFFECT_CONFIRMED findings of the remedy's slot (%v), want 1", found, err)
	}

	d := w.driver()
	var firstRep exposure.Report
	for run := 1; run <= 2; run++ {
		rep, err := d.ProcessWatchClosed(ctx(t), tenantA)
		if err != nil {
			t.Fatalf("run %d: %v", run, err)
		}
		if run == 1 {
			firstRep = rep
			if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.Recorded {
				t.Fatalf("run 1: %+v, want the late success recorded (400 against a reservation of 300)", rep)
			}
			continue
		}
		if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.AlreadyHandled {
			t.Fatalf("run 2: %+v, want the close already handled", rep)
		}
	}

	events := w.chainIs(t,
		trustStep("EXPOSURE_RESERVED"),
		outcomeStep("VERIFICATION_READ"), outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED"),
		trustStep("EXPOSURE_RECORDED"))
	noEvent(t, events, "EXPOSURE_RELEASED")
	if events[1].Correlation != corr || events[3].Correlation != corrOrig {
		t.Fatalf("the finding of the remedy is under %s and the first read of the original under %s", events[1].Correlation, events[3].Correlation)
	}
	wc := decode[contracts.RecordEventV4PostRemedyWatchClosedPayload](t, events[5])
	if wc.Result != contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS || wc.IncidentId == nil || wc.EvidenceHash == nil || string(*wc.EvidenceHash) != hashOf(t, w, events[3].ID) {
		t.Fatalf("the close: %+v, want LATE_SUCCESS naming the incident and the first read's payload hash", wc)
	}
	rc := decode[contracts.RecordEventV4ExposureRecordedPayload](t, events[6])
	if rc.Magnitude != 100 || rc.UsedMagnitude != 400 || string(rc.IncidentId) != string(*wc.IncidentId) || firstRep.Handled[0].ExposureEventID != events[6].ID {
		t.Fatalf("EXPOSURE_RECORDED: %+v, want the excess 100 of the incident", rc)
	}

	// Outcome's rows: one watch, closed LATE_SUCCESS in the opening transaction; one incident with the full magnitude. Trust's: held late, never released, 100 of excess counted.
	var watchID string
	if err := w.admin.QueryRow(ctx(t), `SELECT post_remedy_watch_id FROM post_remedy_watch WHERE tenant_id = $1`, tenantA).Scan(&watchID); err != nil {
		t.Fatal(err)
	}
	if row := w.watch(t, watchID); row.State != "CLOSED" || row.Result != "LATE_SUCCESS" || row.Incident != string(*wc.IncidentId) || row.OpenedEvent != events[2].ID || row.ClosedEvent != events[5].ID {
		t.Fatalf("the watch as Outcome reads it: %+v", row)
	}
	var openXmin, closeXmin string
	if err := w.admin.QueryRow(ctx(t), `SELECT (SELECT xmin::text FROM record_event WHERE event_id = $1), (SELECT xmin::text FROM record_event WHERE event_id = $2)`, events[2].ID, events[5].ID).Scan(&openXmin, &closeXmin); err != nil || openXmin != closeXmin {
		t.Fatalf("the watch opened in transaction %s and closed in %s (%v): the late success is caught in the opening transaction", openXmin, closeXmin, err)
	}
	if row := w.incident(t, string(*wc.IncidentId)); row.Magnitude != 400 || row.Unit != unit || row.Decision != r.dec {
		t.Fatalf("the incident as Outcome reads it: %+v", row)
	}
	if tr := w.trustRows(t); len(tr.Releases) != 0 || !tr.LateHeld[r.dec] || tr.Excess[string(*wc.IncidentId)] != 100 {
		t.Fatalf("Trust's rows: %+v", tr)
	}
	if used, _ := w.meterRead(t); used != 400 {
		t.Fatalf("meter used %d, want 400: the room stays taken and the excess is counted", used)
	}
	if _, err := w.reserve(t, "dec_nobody", 601); err == nil {
		t.Fatal("a reservation of 601 was admitted over a meter at 400 of 1000")
	}
}

// hashOf is the payload hash of the chain row of an event, as the test's own record_read login reads it.
func hashOf(t testing.TB, w *world, eventID string) string {
	t.Helper()
	var h string
	if err := w.audit.QueryRow(ctx(t), `SELECT payload_hash FROM record_read_chain_t() WHERE event_id = $1`, eventID).Scan(&h); err != nil {
		t.Fatalf("payload hash of %s: %v", eventID, err)
	}
	return h
}

// A1129, A1138; REQ-TRU-014, REQ-VER-007; INV-37, INV-32, INV-11: a mistaken NO_LATE_SUCCESS close of a watch that has an incident. Outcome's raw writer path is refused by the database (class 23) and the
// writer refuses it too; and when the Record is forged to hold a POST_REMEDY_WATCH_CLOSED{NO_LATE_SUCCESS} that core-outcome appended after an INCIDENT_OPENED of the same decision, bypassing the
// table functions (the append is allowed, it is the Record), Trust's Driver re-checks the Record in its own transaction, releases nothing and returns the typed error.
func TestA1129AMistakenNoLateSuccessCloseWithAnIncidentIsRefusedByTheDatabaseAndByTrustsRecheck(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 4, false)
	w.mustReserve(t, r.dec, 300)
	opened := w.open(t, r)

	// Outcome opens the incident of the watch (the watch stays OPEN, the safe state)
	c := ctx(t)
	tx, err := w.out.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	inc, err := w.writer().OpenIncident(c, tx, postremedy.IncidentRequest{TenantID: tenantA, CorrelationID: corr, WatchID: opened.WatchID, Unit: unit, Magnitude: 450})
	if err != nil {
		_ = tx.Rollback(c)
		t.Fatalf("open the incident: %v", err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
	if row := w.watch(t, opened.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch is %s after an incident alone, want OPEN", row.State)
	}
	w.clk.Advance(time.Duration(windowSecs+1) * time.Second) // the window is over: only the incident stands in the way

	before := len(w.record(t))
	// the database refuses Outcome's raw writer path (its own function, on its own login, in READ COMMITTED)
	tx, err = w.out.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	_, rawErr := tx.Exec(c, `SELECT post_remedy_watch_close($1, 'NO_LATE_SUCCESS', NULL::text, NULL::text, $2)`, opened.WatchID, inc.EventID)
	_ = tx.Rollback(c)
	pe, ok := refusedBy(rawErr, "23")
	if !ok || pe.Code != "23000" || !strings.Contains(pe.Message, "an incident") {
		t.Fatalf("the raw close: %v, want an integrity refusal (class 23) naming the incident", rawErr)
	}
	// and the writer refuses it before it writes anything
	if _, err := w.writer().CloseWatch(c, postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: opened.WatchID}); !errors.Is(err, postremedy.ErrIncidentOnWatch) {
		t.Fatalf("the writer's close with no late success: %v, want ErrIncidentOnWatch", err)
	}
	if after := len(w.record(t)); after != before {
		t.Fatalf("the Record holds %d events after the refused closes, %d before", after, before)
	}
	if row := w.watch(t, opened.WatchID); row.State != "OPEN" || row.Result != "" {
		t.Fatalf("the watch as Outcome reads it: %+v, want it still OPEN", row)
	}
	// Trust, with no close on the Record, has nothing to do
	if rep, err := w.driver().ProcessWatchClosed(c, tenantA); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("the Driver before any close: %+v %v", rep, err)
	}

	// the forged Record: core-outcome appends the mistaken close through the chain appender on its own login, bypassing the table functions
	w.forgeNoLateClose(t, opened.WatchID, r)
	events := w.chainIs(t,
		trustStep("EXPOSURE_RESERVED"),
		outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED"))
	if wc := decode[contracts.RecordEventV4PostRemedyWatchClosedPayload](t, events[4]); wc.Result != contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS || wc.IncidentId != nil {
		t.Fatalf("the forged close: %+v", wc)
	}

	d := w.driver()
	rep, err := d.ProcessWatchClosed(c, tenantA)
	if !errors.Is(err, exposure.ErrIncidentOnWatch) {
		t.Fatalf("the Driver: %v, want ErrIncidentOnWatch: the close contradicts the Record", err)
	}
	if len(rep.Handled) != 1 || rep.Handled[0].Action != exposure.IncidentOnWatch || rep.Handled[0].DecisionID != r.dec {
		t.Fatalf("report %+v, want one IncidentOnWatch", rep)
	}
	events = w.chainIs(t,
		trustStep("EXPOSURE_RESERVED"),
		outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED"),
		trustStep("EXPOSURE_RECORDED"))
	noEvent(t, events, "EXPOSURE_RELEASED")
	rc := decode[contracts.RecordEventV4ExposureRecordedPayload](t, events[5])
	if rc.Magnitude != 150 || rc.UsedMagnitude != 450 || string(rc.IncidentId) != inc.IncidentID || rep.Handled[0].ExposureEventID != events[5].ID {
		t.Fatalf("EXPOSURE_RECORDED: %+v, want the incident's excess 150 recorded instead of a release", rc)
	}
	if used, _ := w.meterRead(t); used != 450 {
		t.Fatalf("meter used %d, want 450: the room stays taken and the excess is counted", used)
	}
	// INV-21, A1159: the refusal was recorded once; the next run skips the watch with no error and writes nothing more (this assertion changed with A1159, which is not the A1167 flip above)
	if rep2, err := d.ProcessWatchClosed(c, tenantA); err != nil || len(rep2.Handled) != 1 || rep2.Handled[0].Action != exposure.AlreadyHandled {
		t.Fatalf("second run: %+v, %v, want the watch skipped as AlreadyHandled", rep2, err)
	}
	w.chainIs(t, step{"EXPOSURE_RESERVED", emitterTru},
		outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED"), trustStep("EXPOSURE_RECORDED"))
	if tr := w.trustRows(t); len(tr.Releases) != 0 || !tr.LateHeld[r.dec] || tr.Excess[inc.IncidentID] != 150 {
		t.Fatalf("Trust's rows: %+v", tr)
	}
	// Outcome's table still says OPEN: the Record was forged, the table was not, and Trust never looked at the table
	if row := w.watch(t, opened.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch as Outcome reads it: %+v", row)
	}
}

// forgeNoLateClose appends POST_REMEDY_WATCH_CLOSED{NO_LATE_SUCCESS} as core-outcome through the chain appender, on Outcome's own login, with no table function: the append is allowed, it is the Record.
func (w *world) forgeNoLateClose(t *testing.T, watchID string, r remedy) {
	t.Helper()
	c := ctx(t)
	tx, err := w.out.BeginTx(c, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(c) }()
	version, _ := contracts.EventMinor("POST_REMEDY_WATCH_CLOSED")
	if _, err := w.outRec.Append(c, tx, chain.Event{TenantID: tenantA, CorrelationID: corr, WrittenBy: emitterOut, Actor: emitterOut, EventType: "POST_REMEDY_WATCH_CLOSED", ObjectRef: watchID, SchemaVersion: version,
		Payload: contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(watchID), DecisionId: contracts.CommonV1DecisionId(r.dec),
			SlotKey: contracts.CommonV2SlotKey(r.slot), ClosedAt: contracts.CommonV1Timestamp(w.clk.Now().Format("2006-01-02T15:04:05.000Z")),
			Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS}}); err != nil {
		t.Fatalf("the forged close: %v", err)
	}
	if err := tx.Commit(c); err != nil {
		t.Fatal(err)
	}
}

// A1130, A1138; REQ-TRU-014, REQ-EXE-009; INV-32, INV-03, INV-17: a reservation for a grant that expired never spent is released by Trust (GRANT_EXPIRED) and the room is usable; the reservation of a grant that
// was spent is not released by the expiry, however late the sweep: the spend is the effect. Outcome writes nothing in this scenario.
func TestA1130AnUnspentExpiredGrantIsReleasedByTrustAndASpentGrantsReservationIsNot(t *testing.T) {
	w := newWorld(t)
	expires := w.clk.Now().Add(time.Hour).Truncate(time.Millisecond)
	for _, g := range []struct {
		decision, grant string
		magnitude       int64
	}{{"dec_x1", "grt_x1", 300}, {"dec_x2", "grt_x2", 400}} {
		w.allow(t, g.decision)
		w.plainGrant(t, g.decision, g.grant, expires)
		w.mustReserve(t, g.decision, g.magnitude)
	}
	w.spend(t, "grt_x2") // Execution spends the second grant before its expiry
	w.allow(t, "dec_x3")
	if _, err := w.reserve(t, "dec_x3", 500); !errors.Is(err, exposure.ErrEnvelopeExceeded) {
		t.Fatalf("before the expiry a reservation of 500 on 700: %v, want ErrEnvelopeExceeded", err)
	}

	d := w.driver()
	if rep, err := d.ProcessExpiredGrants(ctx(t), tenantA, expires.Add(-time.Second)); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("a sweep before the expiry: %+v %v, want nothing", rep, err)
	}
	rep, err := d.ProcessExpiredGrants(ctx(t), tenantA, expires.Add(time.Second))
	if err != nil || len(rep.Handled) != 1 || rep.Handled[0].GrantID != "grt_x1" || rep.Handled[0].DecisionID != "dec_x1" || rep.Handled[0].Action != exposure.ExpiredReleased {
		t.Fatalf("the sweep: %+v %v, want grt_x1 expired and released and nothing for the spent grant", rep, err)
	}
	if s := w.grantStatus(t, "grt_x1"); s != "EXPIRED" {
		t.Fatalf("grt_x1 is %s, want EXPIRED", s)
	}
	if s := w.grantStatus(t, "grt_x2"); s != "SPENT" {
		t.Fatalf("grt_x2 is %s, want SPENT", s)
	}
	if used, _ := w.meterRead(t); used != 400 {
		t.Fatalf("meter used %d, want 400: dec_x1's 300 is back, dec_x2's 400 is still taken", used)
	}
	if res, err := w.reserve(t, "dec_x3", 500); err != nil || res.Used != 900 {
		t.Fatalf("a reservation of 500 after the expiry: %+v %v, want it admitted (used 900)", res, err)
	}
	// a late sweep, a day on: the spent grant's reservation is never released by the expiry
	if rep, err := d.ProcessExpiredGrants(ctx(t), tenantA, expires.Add(24*time.Hour)); err != nil || len(rep.Handled) != 0 {
		t.Fatalf("a sweep a day later: %+v %v, want nothing", rep, err)
	}
	if _, err := w.meter().ReleaseExpiredGrant(ctx(t), exposure.ExpireGrantRequest{TenantID: tenantA, CorrelationID: corr, GrantID: "grt_x2", Now: expires.Add(24 * time.Hour)}); !errors.Is(err, exposure.ErrGrantNotExpirable) {
		t.Fatalf("expiring the spent grant: %v, want ErrGrantNotExpirable", err)
	}

	events := w.chainIs(t, trustStep("EXPOSURE_RESERVED"), trustStep("EXPOSURE_RESERVED"), trustStep("EXPOSURE_RELEASED"), trustStep("EXPOSURE_RESERVED"))
	rel := decode[contracts.RecordEventV4ExposureReleasedPayload](t, events[2])
	if string(rel.DecisionId) != "dec_x1" || rel.Reason != contracts.RecordEventV4ExposureReleasedPayloadReasonGRANTEXPIRED || rel.Magnitude != 300 || rel.UsedMagnitude != 400 || rel.LimitMagnitude != envelope ||
		events[2].Object != "dec_x1" || rep.Handled[0].ExposureEventID != events[2].ID {
		t.Fatalf("the release: %+v on %+v", rel, events[2])
	}
	if tr := w.trustRows(t); tr.Releases["dec_x1"] != "GRANT_EXPIRED" || len(tr.Releases) != 1 || tr.Entries["dec_x2"] != 400 || len(tr.Excess) != 0 || len(tr.LateHeld) != 0 {
		t.Fatalf("Trust's rows: %+v", tr)
	}
}
