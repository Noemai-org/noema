package exposuree2e_test

// TRU-17, A1138 (REQ-TRU-014, REQ-VER-007; INV-21, INV-32, EC-E16): replays. Outcome's openers (the post-remedy writer's open, its close, the finding store's open of the watch in the A985 finding's own
// transaction) and Trust's Driver (the watch closes and the expired grants) are run again, and some of them at once: no event and no row is written twice, and the meter does not move. The
// concurrency is real (goroutines against the database's own locks); no failure is mocked.

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/trust/exposure"
)

// snapshot is everything a replay could change: the Record's events (ids, in order), Outcome's rows, Trust's rows and the meter.
func (w *world) snapshot(t testing.TB) string {
	t.Helper()
	var ids []string
	for _, e := range w.record(t) {
		ids = append(ids, e.ID)
	}
	used, limit := w.meterRead(t)
	return fmt.Sprintf("events %v\nwatches %d incidents %d\ntrust %+v\nmeter %d of %d", ids, w.countWatches(t), w.countIncidents(t), w.trustRows(t), used, limit)
}

// together runs the driver n times at once and returns the reports and errors.
func (w *world) together(t testing.TB, n int) ([]exposure.Report, []error) {
	t.Helper()
	reps, errs := make([]exposure.Report, n), make([]error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reps[i], errs[i] = w.driver().ProcessWatchClosed(ctx(t), tenantA)
		}()
	}
	wg.Wait()
	return reps, errs
}

func TestA1138ReplaysOfOutcomesOpenersAndTrustsDriverWriteNothingTwice(t *testing.T) {
	w := newWorld(t)
	expires := w.clk.Now().Add(time.Hour).Truncate(time.Millisecond)

	// the world: remedy 5 whose watch closes with no late success; remedy 6 that reaches ACHIEVED late through an A985 finding whose first read finds the original; a grant that expires unspent
	r5, r6 := w.remedy(t, 5, false), w.remedy(t, 6, true)
	w.mustReserve(t, r5.dec, 200)
	w.mustReserve(t, r6.dec, 300)
	w.allow(t, "dec_x1")
	w.plainGrant(t, "dec_x1", "grt_x1", expires)
	w.mustReserve(t, "dec_x1", 100)
	openReq := w.openRequest(r5)
	findReq := w.findingRequest(r6, "evr_remedy6", w.firstRead(postremedy.AnswerFound, unit, 450))
	rig := w.findingRig(t)

	var watchID, closeEvent, findingEvent string
	pass := func(first bool) {
		t.Helper()
		// the finding store's opener, in the A985 finding's own transaction (first, while the injected clock still agrees with the database's: a finding is never from the database's future)
		res, err := rig.Record(ctx(t), findReq)
		if err != nil || res.Replayed == first || (first && res.Verdict != verifier.Achieved) {
			t.Fatalf("A985 finding (first %v): %+v %v", first, res, err)
		}
		if first {
			findingEvent = res.EventID
		} else if res.EventID != findingEvent {
			t.Fatalf("the replayed finding names event %s, want %s", res.EventID, findingEvent)
		}
		// Outcome's opener of the post-remedy writer
		open, err := w.writer().OpenWatch(ctx(t), openReq)
		if err != nil || open.Replayed == first {
			t.Fatalf("open (first %v): %+v %v", first, open, err)
		}
		if first {
			watchID = open.WatchID
			w.clk.Advance(time.Duration(windowSecs+1) * time.Second)
		} else if open.WatchID != watchID {
			t.Fatalf("the replayed open names %s, want %s", open.WatchID, watchID)
		}
		// its close
		closed, err := w.writer().CloseWatch(ctx(t), postremedy.CloseRequest{TenantID: tenantA, CorrelationID: corr, WatchID: watchID})
		if err != nil || closed.Replayed == first || closed.Result != postremedy.NoLateSuccess {
			t.Fatalf("close (first %v): %+v %v", first, closed, err)
		}
		if first {
			closeEvent = closed.EventID
		} else if closed.EventID != closeEvent {
			t.Fatalf("the replayed close names event %s, want %s", closed.EventID, closeEvent)
		}
		// Trust's Driver, three at once: the watch closes of both remedies are handled exactly once between them
		reps, errs := w.together(t, 3)
		released, recorded := 0, 0
		for i := range reps {
			if errs[i] != nil {
				t.Fatalf("driver %d (first %v): %v", i, first, errs[i])
			}
			for _, h := range reps[i].Handled {
				switch h.Action {
				case exposure.Released:
					released++
				case exposure.Recorded:
					recorded++
				case exposure.AlreadyHandled:
				default:
					t.Fatalf("driver %d: %+v", i, h)
				}
			}
		}
		if want := map[bool]int{true: 1, false: 0}[first]; released != want || recorded != want {
			t.Fatalf("(first %v) %d released and %d recorded across the drivers, want %d of each", first, released, recorded, want)
		}
		// Trust's sweep of expired grants, twice in a row
		for i := 0; i < 2; i++ {
			rep, err := w.driver().ProcessExpiredGrants(ctx(t), tenantA, expires.Add(time.Second))
			if err != nil {
				t.Fatalf("sweep: %v", err)
			}
			want := 0
			if first && i == 0 {
				want = 1
			}
			if len(rep.Handled) != want {
				t.Fatalf("sweep %d (first %v): %+v, want %d handled", i, first, rep, want)
			}
		}
	}
	pass(true)
	before := w.snapshot(t)
	events := w.chainIs(t,
		trustStep("EXPOSURE_RESERVED"), trustStep("EXPOSURE_RESERVED"), trustStep("EXPOSURE_RESERVED"),
		outcomeStep("VERIFICATION_READ"), outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("INCIDENT_OPENED"), outcomeStep("POST_REMEDY_WATCH_CLOSED"), // remedy 6
		outcomeStep("POST_REMEDY_WATCH_OPENED"), outcomeStep("VERIFICATION_READ"), outcomeStep("POST_REMEDY_WATCH_CLOSED"), // remedy 5
		trustStep("EXPOSURE_RECORDED"), trustStep("EXPOSURE_RELEASED"), trustStep("EXPOSURE_RELEASED")) // the Driver in the Record's order, then the sweep
	if events[11].Object != r6.dec || events[12].Object != r5.dec || events[13].Object != "dec_x1" {
		t.Fatalf("the Trust events are of %s, %s and %s", events[11].Object, events[12].Object, events[13].Object)
	}
	if tr := w.trustRows(t); tr.Releases[r5.dec] != "WATCH_CLOSED" || tr.Releases["dec_x1"] != "GRANT_EXPIRED" || len(tr.Releases) != 2 || !tr.LateHeld[r6.dec] {
		t.Fatalf("Trust's rows after the first pass: %+v", tr)
	}

	pass(false)
	if after := w.snapshot(t); after != before {
		t.Fatalf("a replay changed the world:\nbefore\n%s\nafter\n%s", before, after)
	}
	w.verifies(t)
}
