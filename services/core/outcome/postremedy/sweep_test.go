package postremedy_test

// A1156, A1181 (Outcome's watcher: every watch whose window is over is closed by the sweep, once; REQ-VER-007, REQ-AUD-001, REQ-SEC-004; INV-37, INV-21, INV-12; EC-E16): SweepDue lists the tenant's OPEN
// watches through the database function, closes each one that is due with NO_LATE_SUCCESS through CloseWatch (so every refusal of CloseWatch holds), and leaves a watch with a late success on record
// open and named, because the safe side of a late success is the incident path and never a quiet close. SYNTHETIC data only (AGENT-25).

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
)

func TestTheSweepClosesTheWatchesWhoseWindowIsOverAndOnlyThose(t *testing.T) {
	w, _, o1 := watched(t)
	w.clk.Advance(30 * time.Minute)
	r2 := w.remedy(t, 2)
	o2 := w.open(t, r2)
	w.clk.Advance(30 * time.Minute) // the first window (an hour) is over; the second has half an hour left
	rep, err := w.writerA().SweepDue(ctx(t), tenantA, 10)
	if err != nil || len(rep.Closed) != 1 || rep.Closed[0].WatchID != o1.WatchID || rep.Closed[0].Result != postremedy.NoLateSuccess || rep.StillOpen != 1 {
		t.Fatalf("sweep: %+v, %v; want the first watch closed and the second still open", rep, err)
	}
	if row := w.watchRow(t, o1.WatchID); row.State != "CLOSED" {
		t.Fatalf("the due watch is %s", row.State)
	}
	if row := w.watchRow(t, o2.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch with time left is %s", row.State)
	}
	// a second sweep of the same instant closes nothing and writes nothing
	if again, err := w.writerA().SweepDue(ctx(t), tenantA, 10); err != nil || len(again.Closed) != 0 || again.StillOpen != 1 {
		t.Fatalf("second sweep: %+v, %v", again, err)
	}
	w.held(t, 3, 2, 0) // two opened, one closed
	w.clk.Advance(30 * time.Minute)
	if last, err := w.writerA().SweepDue(ctx(t), tenantA, 10); err != nil || len(last.Closed) != 1 || last.Closed[0].WatchID != o2.WatchID || last.StillOpen != 0 {
		t.Fatalf("third sweep: %+v, %v", last, err)
	}
	w.verifies(t, tenantA)
}

func TestTheSweepLeavesAWatchWithALateSuccessOnRecordOpenAndNamesIt(t *testing.T) {
	w, r, o := watched(t)
	late := w.late(t, r)
	w.plantRow(t, tenantA, late.FindingID, r.slot, 1, late.FindingEventID, "EFFECT_CONFIRMED")
	w.clk.Advance(time.Hour)
	rep, err := w.writerA().SweepDue(ctx(t), tenantA, 10)
	if err != nil {
		t.Fatalf("a late success on record is a held watch, not an error: %v", err)
	}
	if len(rep.Closed) != 0 || len(rep.LateSuccessFound) != 1 || rep.LateSuccessFound[0] != o.WatchID {
		t.Fatalf("sweep: %+v; want the watch named as having a late success and none closed", rep)
	}
	if row := w.watchRow(t, o.WatchID); row.State != "OPEN" {
		t.Fatalf("the watch is %s: a late success is never closed with NO_LATE_SUCCESS", row.State)
	}
}

func TestTheSweepRefusesABadRequest(t *testing.T) {
	w := newWorld(t)
	for _, c := range []struct {
		tenant string
		limit  int
	}{{"", 10}, {tenantA, 0}, {tenantA, -1}, {tenantA, math.MaxInt32 + 1}} { // SEC-07 (SR2 on noema#2120): a limit above MaxInt32 is refused before it is narrowed to the database's int32
		if _, err := w.writerA().SweepDue(ctx(t), c.tenant, c.limit); !errors.Is(err, postremedy.ErrRequest) {
			t.Errorf("SweepDue(%q, %d): %v; want ErrRequest", c.tenant, c.limit, err)
		}
	}
}
