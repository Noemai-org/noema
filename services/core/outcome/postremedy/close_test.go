package postremedy_test

// OUT-06 slice 3 (A1113, A1115; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-11, INV-12; EC-E16, PERD 32.4; A893, A945): CloseWatch closes a watch with POST_REMEDY_WATCH_CLOSED, and on a late
// success opens the incident first with INCIDENT_OPENED. Every Record event is core-outcome's, with the payload of record-event.v4 minor 4.4, written in the transaction of the table row it binds.

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

// watched is a world with remedy 1 dispatched and its watch open at the base instant.
func watched(t *testing.T) (*world, remedy, postremedy.OpenResult) {
	t.Helper()
	w := newWorld(t)
	r := w.remedy(t, 1)
	return w, r, w.open(t, r)
}

// lateWatched is watched, with the exposure Trust reserved for the remedy (5 of the unit) and the finding that says the original exists, ten minutes after the watch opened.
func lateWatched(t *testing.T) (*world, remedy, postremedy.OpenResult, postremedy.LateSuccess) {
	t.Helper()
	w, r, o := watched(t)
	w.reserveExposure(t, r, unit, 5)
	w.clk.Advance(10 * time.Minute)
	return w, r, o, w.late(t, r)
}

func closeReq(o postremedy.OpenResult, late *postremedy.LateSuccess) postremedy.CloseRequest {
	return postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: o.WatchID, Late: late}
}

// REQ-VER-007, REQ-AUD-001, INV-37: after the window, with no finding that says the original exists, the watch closes with NO_LATE_SUCCESS: one event after the opening one, core-outcome, 4.4, the
// payload of the contract with no incident; the row is CLOSED by it in the same transaction; `closed_at` is the event's instant; the window's end itself counts as over (A893).
func TestCloseWithNoLateSuccessWritesTheClosedEventAndClosesTheRowInOneTransaction(t *testing.T) {
	w, r, o := watched(t)
	w.clk.Advance(time.Hour) // exactly the end of the window
	res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
	if err != nil || res.Replayed || res.Result != "NO_LATE_SUCCESS" || res.EventID == "" || res.IncidentID != "" || res.WatchID != o.WatchID || !res.ClosedAt.Equal(w.clk.Now()) {
		t.Fatalf("close: %+v %v", res, err)
	}
	evs := w.events(t, tenantA, allThree...)
	if len(evs) != 2 || evs[0].Type != "POST_REMEDY_WATCH_OPENED" || evs[1].Type != "POST_REMEDY_WATCH_CLOSED" || evs[1].Seq <= evs[0].Seq {
		t.Fatalf("events %+v, want the opening one and then the closing one", evs)
	}
	e := evs[1]
	if e.WrittenBy != "core-outcome" || e.Actor != "core-outcome" || e.Column != "4.4" || e.Signed != "4.4" || e.ObjectRef != o.WatchID || e.Correlation != corr || e.ID != res.EventID || !e.At.Equal(w.clk.Now()) {
		t.Errorf("event %+v, want core-outcome, 4.4 in the column and in the signed body, object_ref %s, correlation %s, the clock's instant", e, o.WatchID, corr)
	}
	var p contracts.RecordEventV4PostRemedyWatchClosedPayload
	decodeStrict(t, e.Payload, &p)
	want := contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(o.WatchID), DecisionId: contracts.CommonV1DecisionId(r.dec),
		SlotKey: contracts.CommonV2SlotKey(r.slot), ClosedAt: "2026-12-10T10:00:00.000Z", Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultNOLATESUCCESS}
	if p != want {
		t.Errorf("payload %+v, want %+v (no incident)", p, want)
	}
	row := w.watchRow(t, o.WatchID)
	if row.State != "CLOSED" || row.Result != "NO_LATE_SUCCESS" || row.ClosedEvent != e.ID || row.Incident != "" || row.ClosedAt == nil || !row.ClosedAt.Equal(w.clk.Now()) {
		t.Errorf("row %+v, want CLOSED NO_LATE_SUCCESS by %s at %v", row, e.ID, w.clk.Now())
	}
	if row.Xmin != e.Xmin {
		t.Errorf("the row was closed by transaction %s and its event written by %s: they must be one transaction (EC-E16)", row.Xmin, e.Xmin)
	}
	w.held(t, 2, 1, 0)
	w.verifies(t, tenantA)
}

// A893, INV-37: the exposure is not given back before the window is over. One millisecond early is refused, with the window's end named, and nothing is written; at the end it closes.
func TestCloseWithNoLateSuccessBeforeTheWindowEndsWritesNothing(t *testing.T) {
	w, _, o := watched(t)
	w.clk.Advance(time.Hour - time.Millisecond)
	res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
	if !errors.Is(err, postremedy.ErrWindowOpen) || res != (postremedy.CloseResult{}) {
		t.Fatalf("one millisecond early: %+v %v, want ErrWindowOpen and an empty result", res, err)
	}
	w.held(t, 1, 1, 0)
	if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch is %s after a refused close", row.State)
	}
	w.clk.Advance(time.Millisecond)
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil)); err != nil {
		t.Fatalf("control: at the end of the window it closes: %v", err)
	}
}

// INV-37, A1026: a finding that says the original exists, at an epoch of the slot before the remedy's, forbids NO_LATE_SUCCESS whatever the clock says. The watch stays open until it closes with LATE_SUCCESS.
func TestCloseWithNoLateSuccessIsRefusedWhileAFindingSaysTheOriginalExists(t *testing.T) {
	w, r, o, late := lateWatched(t)
	w.plantRow(t, tenantA, late.FindingID, r.slot, 1, late.FindingEventID, "EFFECT_CONFIRMED") // a row of the original's epoch, planted: the writer refuses a close on one although none is required
	w.clk.Advance(time.Hour)
	if res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil)); !errors.Is(err, postremedy.ErrLateSuccessFound) || res != (postremedy.CloseResult{}) {
		t.Fatalf("a late success on record: %+v %v, want ErrLateSuccessFound and an empty result", res, err)
	}
	w.held(t, 1, 1, 0)
	// the remedy's own confirmation (epoch 2) is the remedy, not a late success of the original
	w2, r2, o2 := watched(t)
	w2.plantedFinding(t, w2.outA, tenantA, "evr_own2", r2.slot, 2, "EFFECT_CONFIRMED", contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND)
	w2.clk.Advance(time.Hour)
	if _, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, nil)); err != nil {
		t.Errorf("a finding at the remedy's own epoch must not forbid the close: %v", err)
	}
	// a finding of another slot is not this slot's
	w3, _, o3 := watched(t)
	w3.plantedFinding(t, w3.outA, tenantA, "evr_other3", "ex.record|rec_other", 1, "EFFECT_CONFIRMED", contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND)
	w3.clk.Advance(time.Hour)
	if _, err := w3.writerA().CloseWatch(ctx(t), closeReq(o3, nil)); err != nil {
		t.Errorf("a finding of another slot must not forbid the close: %v", err)
	}
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &late)); err != nil {
		t.Fatalf("control: the same watch closes with the late success: %v", err)
	}
}

// REQ-VER-007, REQ-AUD-001, INV-37, EC-E16, A1133: a late success writes INCIDENT_OPENED, binds the incident row to it, then writes POST_REMEDY_WATCH_CLOSED naming the incident and the evidence hash and closes
// the row, all in one transaction. The events are core-outcome's, at the minor the contract's table gives each type, in that order; each payload is the contract's; the instants are the injected
// clock's. The evidence hash is the payload_hash of the chain row of the VERIFICATION_READ the late success rests on. No slot finding row is written or required (A1133).
func TestCloseWithALateSuccessOpensTheIncidentThenClosesTheWatchInOneTransaction(t *testing.T) {
	w, r, o, late := lateWatched(t) // ten minutes into the window: a late success closes the watch early
	rowsBefore := w.slotFindings(t)
	res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &late))
	if err != nil || res.Replayed || res.Result != "LATE_SUCCESS" || res.IncidentID == "" || res.IncidentEventID == "" || res.EventID == "" || !res.ClosedAt.Equal(w.clk.Now()) {
		t.Fatalf("close: %+v %v", res, err)
	}
	wantHash := w.payloadHash(t, late.FindingEventID)
	if res.EvidenceHash != wantHash || !strings.HasPrefix(wantHash, "sha256:") {
		t.Errorf("evidence hash %q, want the payload_hash of the finding's chain row %q", res.EvidenceHash, wantHash)
	}
	if w.slotFindings(t) != rowsBefore {
		t.Errorf("%d slot finding rows after the close, %d before: a late success writes none (A1133)", w.slotFindings(t), rowsBefore)
	}
	evs := w.events(t, tenantA, allThree...)
	if len(evs) != 3 || evs[0].Type != "POST_REMEDY_WATCH_OPENED" || evs[1].Type != "INCIDENT_OPENED" || evs[2].Type != "POST_REMEDY_WATCH_CLOSED" {
		t.Fatalf("events %+v, want the opening one, then INCIDENT_OPENED, then the closing one", evs)
	}
	inc, closed := evs[1], evs[2]
	for _, e := range evs[1:] {
		minor, _ := contracts.EventMinor(e.Type)
		if e.WrittenBy != "core-outcome" || e.Actor != "core-outcome" || minor == "" || e.Column != minor || e.Signed != minor || e.Correlation != corr || !e.At.Equal(w.clk.Now()) {
			t.Errorf("event %+v, want core-outcome, the table's minor %q in the column and in the signed body, correlation %s, the clock's instant", e, minor, corr)
		}
	}
	if inc.ObjectRef != res.IncidentID || inc.ID != res.IncidentEventID || closed.ObjectRef != o.WatchID || closed.ID != res.EventID {
		t.Errorf("object refs and ids %+v %+v, result %+v", inc, closed, res)
	}
	var ip contracts.RecordEventV4IncidentOpenedPayload
	decodeStrict(t, inc.Payload, &ip)
	wantInc := contracts.RecordEventV4IncidentOpenedPayload{IncidentId: contracts.RecordEventV4IncidentId(res.IncidentID), DecisionId: contracts.CommonV1DecisionId(r.dec), SlotKey: contracts.CommonV2SlotKey(r.slot),
		Unit: unit, Magnitude: 5, OpenedAt: "2026-12-10T09:10:00.000Z", Kind: contracts.RecordEventV4IncidentOpenedPayloadKindLATESUCCESS}
	if ip != wantInc {
		t.Errorf("incident payload %+v, want %+v", ip, wantInc)
	}
	var cp contracts.RecordEventV4PostRemedyWatchClosedPayload
	decodeStrict(t, closed.Payload, &cp)
	incID := contracts.RecordEventV4IncidentId(res.IncidentID)
	hash := contracts.CommonV1Hash(wantHash)
	wantClosed := contracts.RecordEventV4PostRemedyWatchClosedPayload{PostRemedyWatchId: contracts.RecordEventV4PostRemedyWatchId(o.WatchID), DecisionId: contracts.CommonV1DecisionId(r.dec),
		SlotKey: contracts.CommonV2SlotKey(r.slot), ClosedAt: "2026-12-10T09:10:00.000Z", Result: contracts.RecordEventV4PostRemedyWatchClosedPayloadResultLATESUCCESS, IncidentId: &incID, EvidenceHash: &hash}
	if cp.IncidentId == nil || *cp.IncidentId != incID || cp.EvidenceHash == nil || *cp.EvidenceHash != hash || cp.Result != wantClosed.Result || cp.ClosedAt != wantClosed.ClosedAt ||
		cp.PostRemedyWatchId != wantClosed.PostRemedyWatchId || cp.DecisionId != wantClosed.DecisionId || cp.SlotKey != wantClosed.SlotKey {
		t.Errorf("closing payload %+v, want %+v", cp, wantClosed)
	}
	var state, kind, ev, iunit string
	var mag int64
	var opened time.Time
	var ixmin string
	if err := w.admin.QueryRow(ctx(t), `SELECT state, kind, opened_event_id, unit, magnitude, opened_at, xmin::text FROM incident WHERE incident_id = $1`, res.IncidentID).Scan(&state, &kind, &ev, &iunit, &mag, &opened, &ixmin); err != nil {
		t.Fatal(err)
	}
	if state != "OPEN" || kind != "LATE_SUCCESS" || ev != inc.ID || iunit != unit || mag != 5 || !opened.Equal(w.clk.Now()) {
		t.Errorf("incident row %s %s %s %s %d %v", state, kind, ev, iunit, mag, opened)
	}
	row := w.watchRow(t, o.WatchID)
	if row.State != "CLOSED" || row.Result != "LATE_SUCCESS" || row.Incident != res.IncidentID || row.ClosedEvent != closed.ID || row.ClosedAt == nil || !row.ClosedAt.Equal(w.clk.Now()) || row.EvidenceHash != wantHash {
		t.Errorf("watch row %+v, want CLOSED LATE_SUCCESS naming the incident and the hash %s", row, wantHash)
	}
	if ixmin != inc.Xmin || row.Xmin != closed.Xmin || inc.Xmin != closed.Xmin {
		t.Errorf("incident row %s, incident event %s, watch row %s, closing event %s: one transaction must have written all four (EC-E16)", ixmin, inc.Xmin, row.Xmin, closed.Xmin)
	}
	w.held(t, 3, 1, 1)
	w.verifies(t, tenantA)
}

// INV-37, AGENT-09 (a finding is data to check, not a claim), REQ-SEC-004, A1133: the late success is proven by the verified Record, never by the caller's word: a VERIFICATION_READ of core-outcome for this
// tenant, with the finding's id as its object_ref, the answer FOUND, taken after the watch opened. Each forgery below is refused with the watch left open, no incident and no new event; the same
// request with the genuine finding closes it.
func TestCloseWithALateSuccessNeedsAFoundReadOfThisTenantsRecord(t *testing.T) {
	w, _, o, late := lateWatched(t)
	found := contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND
	absent := contracts.RecordEventV4EffectFindingPayloadFindingAnswerABSENTAUTHORITATIVE
	other := w.findingOf(t, w.outA, tenantA, "evr_forge01", found) // a genuine second finding: its id with the first's event is a mix
	absentEv := w.findingOf(t, w.outA, tenantA, "evr_forge02", absent)
	bEv := w.findingOf(t, w.outB, tenantB, "evr_forge07", found)
	foreign := w.appendFinding(t, w.trustA, tenantA, "core-trust", "evr_forge08", found) // a FOUND event that another power wrote
	nonFinding := w.appendOther(t, w.outA, tenantA, "core-outcome", "evr_forge09")       // an event of core-outcome that is not a VERIFICATION_READ
	for name, l := range map[string]postremedy.LateSuccess{
		"a finding that does not exist":          {FindingID: "evr_nothere1", FindingEventID: late.FindingEventID, Unit: unit, Magnitude: 5},
		"an event that does not exist":           {FindingID: late.FindingID, FindingEventID: "recev_nothere1", Unit: unit, Magnitude: 5},
		"the opening event named as the finding": {FindingID: late.FindingID, FindingEventID: o.EventID, Unit: unit, Magnitude: 5},
		"another finding's event":                {FindingID: late.FindingID, FindingEventID: other, Unit: unit, Magnitude: 5},
		"a finding of an absence":                {FindingID: "evr_forge02", FindingEventID: absentEv, Unit: unit, Magnitude: 5},
		"another tenant's finding":               {FindingID: "evr_forge07", FindingEventID: bEv, Unit: unit, Magnitude: 5},
		"a finding event another power wrote":    {FindingID: "evr_forge08", FindingEventID: foreign, Unit: unit, Magnitude: 5},
		"an event that is not a read":            {FindingID: "evr_forge09", FindingEventID: nonFinding, Unit: unit, Magnitude: 5},
		"no finding named":                       {Unit: unit, Magnitude: 5},
	} {
		l := l
		res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &l))
		if res != (postremedy.CloseResult{}) || (!errors.Is(err, postremedy.ErrNoLateSuccess) && !errors.Is(err, postremedy.ErrRequest)) {
			t.Errorf("%s: %+v %v, want ErrNoLateSuccess and an empty result", name, res, err)
		}
		w.held(t, 1, 1, 0)
		if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
			t.Fatalf("%s: the watch is %s", name, row.State)
		}
	}
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &late)); err != nil {
		t.Fatalf("control: the genuine finding closes the watch: %v", err)
	}
	w.held(t, 3, 1, 1)
}

// A1133, INV-37: a read that was taken before the watch opened is not the watch's evidence. A FOUND read already on the Record when the watch opens cannot close it; the one the first read writes at
// the opening, and any later one, can.
func TestCloseWithALateSuccessRefusesAReadFromBeforeTheWatchOpened(t *testing.T) {
	w := newWorld(t)
	r := w.remedy(t, 1)
	earlier := w.findingOf(t, w.outA, tenantA, "evr_before1", contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND)
	o := w.open(t, r)
	l := postremedy.LateSuccess{FindingID: "evr_before1", FindingEventID: earlier, Unit: unit, Magnitude: 5}
	if res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &l)); !errors.Is(err, postremedy.ErrNoLateSuccess) || res != (postremedy.CloseResult{}) {
		t.Fatalf("a read from before the watch opened: %+v %v, want ErrNoLateSuccess", res, err)
	}
	w.held(t, 1, 1, 0)
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, ptr(w.late(t, r)))); err != nil {
		t.Fatalf("control: a read taken after the opening closes it: %v", err)
	}
}

// A1134, A893, INV-32: a real effect is never refused from the Record. The incident records the full realised magnitude and its unit, as the caller gives them, whether or not Trust holds a reservation
// for the remedy, whatever its size, and whether the reservation was released already; Trust handles the excess. A magnitude that is no integer of 1 to 2^53-1 and a unit that is no unit are still a
// malformed request, and nothing is written.
func TestTheIncidentRecordsTheFullRealisedMagnitudeWhetherOrNotAReservationExists(t *testing.T) {
	for name, c := range map[string]struct {
		u    string
		mag  int64
		prep func(*testing.T, *world, remedy)
	}{
		"a reservation of the same size":      {unit, 5, func(t *testing.T, w *world, r remedy) { w.reserveExposure(t, r, unit, 5) }},
		"a magnitude above the reserved":      {unit, 9, func(t *testing.T, w *world, r remedy) { w.reserveExposure(t, r, unit, 5) }},
		"another unit than the reserved":      {"ex.unit.other", 5, func(t *testing.T, w *world, r remedy) { w.reserveExposure(t, r, unit, 5) }},
		"no reservation at all":               {unit, 7, func(*testing.T, *world, remedy) {}},
		"a reservation that was released":     {unit, 5, func(t *testing.T, w *world, r remedy) { w.reserveExposure(t, r, unit, 5); w.releaseExposure(t, r) }},
		"the largest magnitude the contracts": {unit, 9007199254740991, func(*testing.T, *world, remedy) {}},
	} {
		t.Run(name, func(t *testing.T) {
			w, r, o := watched(t)
			c.prep(t, w, r)
			w.clk.Advance(10 * time.Minute)
			l := w.late(t, r)
			l.Unit, l.Magnitude = c.u, c.mag
			res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &l))
			if err != nil || res.Result != "LATE_SUCCESS" || res.IncidentID == "" {
				t.Fatalf("a real effect was refused: %+v %v", res, err)
			}
			var gotUnit string
			var mag int64
			if err := w.admin.QueryRow(ctx(t), `SELECT unit, magnitude FROM incident WHERE incident_id = $1`, res.IncidentID).Scan(&gotUnit, &mag); err != nil || gotUnit != c.u || mag != c.mag {
				t.Errorf("incident %s %d (%v), want the caller's %s %d in full", gotUnit, mag, err, c.u, c.mag)
			}
			var p contracts.RecordEventV4IncidentOpenedPayload
			decodeStrict(t, w.events(t, tenantA, "INCIDENT_OPENED")[0].Payload, &p)
			if string(p.Unit) != c.u || p.Magnitude != c.mag {
				t.Errorf("INCIDENT_OPENED %s %d, want %s %d", p.Unit, p.Magnitude, c.u, c.mag)
			}
		})
	}
	w, _, o, late := lateWatched(t)
	for name, c := range map[string]struct {
		u   string
		mag int64
	}{"a magnitude of zero": {unit, 0}, "a negative magnitude": {unit, -5}, "a magnitude above 2^53-1": {unit, 9007199254740992}, "a unit that is no unit": {"items", 5}} {
		l := late
		l.Unit, l.Magnitude = c.u, c.mag
		if res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &l)); !errors.Is(err, postremedy.ErrRequest) || res != (postremedy.CloseResult{}) {
			t.Errorf("%s: %+v %v, want ErrRequest", name, res, err)
		}
		w.held(t, 1, 1, 0)
	}
}

// REQ-VER-007: a watch that was never opened is never closed (no event, no row); a watch of another tenant is not this tenant's to close; a malformed request writes nothing.
func TestCloseOfAWatchThatWasNeverOpenedWritesNothing(t *testing.T) {
	w, _, o := watched(t)
	w.clk.Advance(time.Hour)
	res, err := w.writerA().CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: "prw_neveropened"})
	if !errors.Is(err, postremedy.ErrNoSuchWatch) || res != (postremedy.CloseResult{}) {
		t.Fatalf("a watch never opened: %+v %v, want ErrNoSuchWatch and an empty result", res, err)
	}
	wb := w.writer(w.outB, w.readB, 0)
	if _, err := wb.CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantB, CorrelationID: corr, WatchID: o.WatchID}); !errors.Is(err, postremedy.ErrNoSuchWatch) {
		t.Errorf("another tenant's watch: %v, want ErrNoSuchWatch", err)
	}
	for name, q := range map[string]postremedy.CloseRequest{
		"a tenant":      {TenantID: "tenant", CorrelationID: corr, WatchID: o.WatchID},
		"a correlation": {TenantID: tenantA, CorrelationID: "corr", WatchID: o.WatchID},
		"a watch id":    {TenantID: tenantA, CorrelationID: corr, WatchID: "watch"},
		"a unit":        {TenantID: tenantA, CorrelationID: corr, WatchID: o.WatchID, Late: &postremedy.LateSuccess{FindingID: "evr_x1", FindingEventID: "recev_x1", Unit: "", Magnitude: 1}},
	} {
		if _, err := w.writerA().CloseWatch(ctx(t), q); !errors.Is(err, postremedy.ErrRequest) {
			t.Errorf("%s: %v, want ErrRequest", name, err)
		}
	}
	w.held(t, 1, 1, 0)
	if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch is %s", row.State)
	}
}

// INV-37, AGENT-08: a watch that closed already is a replay: nothing is written, and the first close is returned. Closing it with the other result is an error, never a second close: a late success
// after a close with none is escalated, not absorbed (A893).
func TestCloseOfAClosedWatchIsAReplayAndWritesNothing(t *testing.T) {
	w, _, o := watched(t)
	w.clk.Advance(time.Hour)
	first, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
	if err != nil {
		t.Fatal(err)
	}
	w.clk.Advance(time.Minute)
	again, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil))
	if err != nil || !again.Replayed || again.EventID != first.EventID || again.Result != "NO_LATE_SUCCESS" || !again.ClosedAt.Equal(first.ClosedAt) {
		t.Fatalf("replay: %+v %v, want the first close %+v, replayed", again, err, first)
	}
	late := postremedy.LateSuccess{FindingID: "evr_x1", FindingEventID: "recev_x1", Unit: unit, Magnitude: 5}
	if res, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &late)); !errors.Is(err, postremedy.ErrClosedDifferently) || res != (postremedy.CloseResult{}) {
		t.Errorf("a late success of a watch closed with none: %+v %v, want ErrClosedDifferently", res, err)
	}
	w.held(t, 2, 1, 0)

	w2, _, o2, l2 := lateWatched(t)
	first2, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, &l2))
	if err != nil {
		t.Fatal(err)
	}
	again2, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, &l2))
	if err != nil || !again2.Replayed || again2.EventID != first2.EventID || again2.IncidentID != first2.IncidentID || again2.IncidentEventID != first2.IncidentEventID || again2.Result != "LATE_SUCCESS" {
		t.Fatalf("replay of a late success: %+v %v, want %+v, replayed", again2, err, first2)
	}
	w2.clk.Advance(time.Hour)
	if _, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, nil)); !errors.Is(err, postremedy.ErrClosedDifferently) {
		t.Errorf("no late success asked of a watch closed with one: %v, want ErrClosedDifferently", err)
	}
	w2.held(t, 3, 1, 1)
	w2.verifies(t, tenantA)
}

// INV-37, REQ-AUD-001: two closers of one watch at once write one close. The loser's transaction fails on the database's own state check and rolls its events back with it; it then reads the watch and
// answers with the winner's close as a replay.
func TestTwoConcurrentClosersWriteOneClose(t *testing.T) {
	for name, late := range map[string]bool{"no late success": false, "late success": true} {
		t.Run(name, func(t *testing.T) {
			var w *world
			var req postremedy.CloseRequest
			if late {
				var o postremedy.OpenResult
				var l postremedy.LateSuccess
				w, _, o, l = lateWatched(t)
				req = closeReq(o, &l)
			} else {
				var o postremedy.OpenResult
				w, _, o = watched(t)
				w.clk.Advance(time.Hour)
				req = closeReq(o, nil)
			}
			const n = 4
			results := make([]postremedy.CloseResult, n)
			errs := make([]error, n)
			var wg sync.WaitGroup
			for i := 0; i < n; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					results[i], errs[i] = w.writerA().CloseWatch(ctx(t), req)
				}(i)
			}
			wg.Wait()
			fresh := 0
			for i := range results {
				if errs[i] != nil {
					t.Fatalf("closer %d: %v", i, errs[i])
				}
				if !results[i].Replayed {
					fresh++
				}
				if results[i].EventID != results[0].EventID || results[i].Result != results[0].Result || results[i].IncidentID != results[0].IncidentID {
					t.Errorf("closer %d returned %+v, want the one close %+v", i, results[i], results[0])
				}
			}
			if fresh != 1 {
				t.Errorf("%d closers wrote the close, want one", fresh)
			}
			if late {
				w.held(t, 3, 1, 1)
			} else {
				w.held(t, 2, 1, 0)
			}
			w.verifies(t, tenantA)
		})
	}
}

// EC-E16, PERD 32.4: the Record comes first and a failed append leaves nothing. A late success appends two events: a refusal of the first leaves nothing, and a refusal of the second takes the first, the
// incident row and the incident event with it. A close with none appends one. In every case the watch is still OPEN, and the same request on a healthy Record then closes it.
func TestCloseWhoseAppendFailsLeavesNothing(t *testing.T) {
	w, _, o, late := lateWatched(t)
	for _, n := range []int32{1, 2} {
		res, err := w.writer(w.outA, w.readA, n).CloseWatch(ctx(t), closeReq(o, &late))
		if !errors.Is(err, postremedy.ErrRecord) || res != (postremedy.CloseResult{}) {
			t.Fatalf("append %d refused: %+v %v, want ErrRecord and an empty result", n, res, err)
		}
		w.held(t, 1, 1, 0)
		if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
			t.Fatalf("append %d refused: the watch is %s", n, row.State)
		}
	}
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, &late)); err != nil {
		t.Fatalf("control: a healthy Record closes it: %v", err)
	}
	w.held(t, 3, 1, 1)
	w.verifies(t, tenantA)

	w2, _, o2 := watched(t)
	w2.clk.Advance(time.Hour)
	if res, err := w2.writer(w2.outA, w2.readA, 1).CloseWatch(ctx(t), closeReq(o2, nil)); !errors.Is(err, postremedy.ErrRecord) || res != (postremedy.CloseResult{}) {
		t.Fatalf("the closing append refused: %+v %v, want ErrRecord", res, err)
	}
	w2.held(t, 1, 1, 0)
	if _, err := w2.writerA().CloseWatch(ctx(t), closeReq(o2, nil)); err != nil {
		t.Fatalf("control: %v", err)
	}
}

// REQ-SEC-004, INV-12: a writer on a login that is not Outcome's closes nothing and writes no event.
func TestCloseOnAnotherPowersLoginWritesNothing(t *testing.T) {
	w, _, o := watched(t)
	w.clk.Advance(time.Hour)
	if _, err := w.writer(w.execA, w.readA, 0).CloseWatch(ctx(t), closeReq(o, nil)); err == nil {
		t.Fatal("an Execution login closed a watch")
	}
	w.held(t, 1, 1, 0)
	if _, err := w.writerA().CloseWatch(ctx(t), closeReq(o, nil)); err != nil {
		t.Fatalf("control: %v", err)
	}
}

// INV-21, INV-37: time comes from the writer's own injected clock and from nothing else. The appender's clock is not the writer's: every event carries the writer's instant, and the instant is taken
// to the millisecond, so the close, the payload and the row agree on it.
func TestTheEventsCarryTheWritersInstantNotTheAppenders(t *testing.T) {
	w, _, o := watched(t)
	w.clk.Advance(time.Hour + 400*time.Microsecond)
	wr := w.writerA()
	skewed := *wr.Rec
	skewed.Clock = fixedAt(base.Add(99 * time.Hour))
	wr.Rec = &skewed
	res, err := wr.CloseWatch(ctx(t), closeReq(o, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := base.Add(time.Hour)
	evs := w.events(t, tenantA, "POST_REMEDY_WATCH_CLOSED")
	if len(evs) != 1 || !evs[0].At.Equal(want) || !res.ClosedAt.Equal(want) {
		t.Fatalf("closing event %+v, result %v: want the writer's instant to the millisecond, %v", evs, res.ClosedAt, want)
	}
	if row := w.watchRow(t, o.WatchID); row.ClosedAt == nil || !row.ClosedAt.Equal(want) {
		t.Errorf("row closed at %v, want %v", row.ClosedAt, want)
	}
}

type fixedAt time.Time

func (f fixedAt) Now() time.Time { return time.Time(f) }

// INV-37, REQ-AUD-001: the Record is believed only when it verifies from genesis. A reader that serves another tenant's chain (whose first event does not follow this tenant's genesis) is refused for the
// open and for the close, and nothing is written.
func TestARecordThatDoesNotVerifyIsNotBelieved(t *testing.T) {
	w, _, o, late := lateWatched(t)
	w.findingOf(t, w.outB, tenantB, "evr_chainb", contracts.RecordEventV4EffectFindingPayloadFindingAnswerFOUND) // tenant B's chain is not empty
	wr := w.writer(w.outA, w.readB, 0)
	if _, err := wr.CloseWatch(ctx(t), closeReq(o, &late)); !errors.Is(err, postremedy.ErrUnreadableRecord) {
		t.Errorf("close on a chain that does not verify: %v, want ErrUnreadableRecord", err)
	}
	r2 := w.remedy(t, 2)
	if _, err := wr.OpenWatch(ctx(t), r2.openRequest()); !errors.Is(err, postremedy.ErrUnreadableRecord) {
		t.Errorf("open on a chain that does not verify: %v, want ErrUnreadableRecord", err)
	}
	w.held(t, 1, 1, 0)
}

// After is not used by this test clock: a test that waits on it is wrong, so it says so.
func (f fixedAt) After(time.Duration) <-chan time.Time {
	panic("synthetic clock: After is not used here")
}
