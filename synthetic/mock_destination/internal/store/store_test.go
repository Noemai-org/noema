package store

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/synthetic/mock_destination/internal/testpg"
)

// SYNTHETIC. REQ-ENV-012 (the payment rail: deterministic, read-only to the runtime, faults act from outside), REQ-ENV-011 (the control
// interface FaultPlan v3 will drive), EC-S16, EC-S17 (late, duplicate and out-of-order events), INV-22 (the truth view).

const (
	start = "2026-10-01T09:40:00Z"
	ref   = "TX-3001"
)

func open(t *testing.T) *Store {
	t.Helper()
	ctx := context.Background()
	st, err := Open(ctx, testpg.New(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.Close)
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	if err := st.Seed(ctx); err != nil {
		t.Fatal(err)
	}
	return st
}

func read(t *testing.T, st *Store) State {
	t.Helper()
	s, found, err := st.ReadState(context.Background(), ref)
	if err != nil || !found {
		t.Fatalf("read %s: found=%v err=%v", ref, found, err)
	}
	return s
}

func TestSeedReadsTheInitialStatusAndTheFixedFacts(t *testing.T) {
	s := read(t, open(t))
	if s.Facts["status"] != "NOT_RECEIVED" || s.Facts["final"] != false || s.Facts["currency"] != "NGN" {
		t.Fatalf("facts %v", s.Facts)
	}
	if _, ok := s.Facts["amount_minor"].(int64); !ok {
		t.Fatalf("amount_minor is whole minor units, got %T", s.Facts["amount_minor"])
	}
	if s.AsOf != start {
		t.Fatalf("the SYNTHETIC clock starts at %s, got %s", start, s.AsOf)
	}
}

func TestTheClockMovesOnlyWhenTheControlAdvancesIt(t *testing.T) {
	st := open(t)
	a, b := read(t, st), read(t, st)
	if a.AsOf != b.AsOf {
		t.Fatalf("reading must not move the clock: %s then %s", a.AsOf, b.AsOf)
	}
	now, err := st.Advance(context.Background(), 90)
	if err != nil || now != "2026-10-01T09:41:30Z" {
		t.Fatalf("advance: %q %v", now, err)
	}
	if _, err := st.Advance(context.Background(), -1); err == nil {
		t.Fatal("the clock never runs backwards")
	}
}

func TestLateSettlementIsInvisibleUntilTheClockReachesItsVisibleTime(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	before := read(t, st)
	err := st.AddEvent(ctx, EventIn{Ref: ref, EventID: "ev-late", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: "2026-10-01T09:41:00Z", VisibleAt: "2026-10-01T10:30:00Z"})
	if err != nil {
		t.Fatal(err)
	}
	if mid := read(t, st); mid.Facts["status"] != "NOT_RECEIVED" || mid.VersionToken != before.VersionToken {
		t.Fatalf("an event not yet visible changed the read: %v", mid)
	}
	if _, err := st.Advance(ctx, 3000); err != nil {
		t.Fatal(err)
	}
	after := read(t, st)
	if after.Facts["status"] != "RECEIVED" || after.Facts["final"] != true || after.Facts["status_effective_at"] != "2026-10-01T09:41:00Z" || after.VersionToken == before.VersionToken {
		t.Fatalf("after the late event became visible: %v", after)
	}
}

func TestOutOfOrderDeliveryDoesNotRollBackTheStatus(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	mustAdd := func(e EventIn) {
		t.Helper()
		if err := st.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	mustAdd(EventIn{Ref: ref, EventID: "ev-b", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: "2026-10-01T09:50:00Z", VisibleAt: start})
	mustAdd(EventIn{Ref: ref, EventID: "ev-a", Kind: "STATUS", Status: "NOT_RECEIVED", EffectiveAt: "2026-10-01T09:45:00Z", VisibleAt: start})
	evs, err := st.Events(ctx, ref)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, e := range evs {
		order = append(order, e.EventID)
	}
	want := []string{"ev-TX-3001-0", "ev-b", "ev-a"}
	if len(order) != 3 || order[1] != want[1] || order[2] != want[2] {
		t.Fatalf("delivery order %v, want b before a", order)
	}
	if evs[1].Seq >= evs[2].Seq {
		t.Fatalf("each event carries its delivery sequence: %v", evs)
	}
	if s := read(t, st); s.Facts["status"] != "RECEIVED" || s.Facts["status_effective_at"] != "2026-10-01T09:50:00Z" {
		t.Fatalf("the later event time wins, whatever the delivery order: %v", s.Facts)
	}
}

func TestADuplicateEventIsDeliveredTwiceAndChangesNothing(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	e := EventIn{Ref: ref, EventID: "ev-dup", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: "2026-10-01T09:45:00Z", VisibleAt: start}
	if err := st.AddEvent(ctx, e); err != nil {
		t.Fatal(err)
	}
	one := read(t, st)
	if err := st.AddEvent(ctx, e); err != nil {
		t.Fatal(err)
	}
	two := read(t, st)
	if one.VersionToken != two.VersionToken || one.Facts["status"] != two.Facts["status"] {
		t.Fatalf("a duplicate changed the read: %v then %v", one, two)
	}
	evs, _ := st.Events(ctx, ref)
	n := 0
	for _, x := range evs {
		if x.EventID == "ev-dup" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("the feed shows the duplicate delivery twice, got %d", n)
	}
}

func TestTheControlRefusesWhatItCannotKeep(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	bad := []EventIn{
		{Ref: "TX-9999", EventID: "e", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: start, VisibleAt: start},
		{Ref: ref, EventID: "e", Kind: "STATUS", Status: "NOT_A_STATUS", EffectiveAt: start, VisibleAt: start},
		{Ref: ref, EventID: "", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: start, VisibleAt: start},
		{Ref: ref, EventID: "e", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: "yesterday", VisibleAt: start},
		{Ref: ref, EventID: "e", Kind: "OTHER", Status: "RECEIVED", EffectiveAt: start, VisibleAt: start},
	}
	for i, e := range bad {
		if err := st.AddEvent(ctx, e); err == nil {
			t.Fatalf("case %d accepted", i)
		}
	}
}

func TestEventsAreImmutableInTheDatabase(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	if _, err := st.pool.Exec(ctx, `UPDATE events SET status = 'x'`); err == nil {
		t.Fatal("an event was updated")
	}
	if _, err := st.pool.Exec(ctx, `DELETE FROM events`); err == nil {
		t.Fatal("an event was deleted")
	}
}

func TestTruthShowsEventsNotYetVisibleAndTheClock(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	_ = st.AddEvent(ctx, EventIn{Ref: ref, EventID: "ev-hidden", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: start, VisibleAt: "2026-10-02T00:00:00Z"})
	tr, err := st.Truth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if tr["clock"] != start {
		t.Fatalf("truth clock %v", tr["clock"])
	}
	evs, _ := tr["events"].([]map[string]any)
	found := false
	for _, e := range evs {
		if e["event_id"] == "ev-hidden" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the benchmark's view holds every event, visible or not: %v", tr)
	}
}
