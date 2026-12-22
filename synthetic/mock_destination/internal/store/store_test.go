package store

import (
	"context"
	"fmt"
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

// Codex P2 on noema#1199 (A894): a redelivery of an already known event ID changes nothing, even when it ties another event's effective time.
func TestARedeliveryOfAKnownEventIDNeverRevertsAStatus(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	before := read(t, st)
	same := EventIn{Ref: ref, EventID: "ev-tie", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: start, VisibleAt: start}
	if err := st.AddEvent(ctx, same); err != nil {
		t.Fatal(err)
	}
	settled := read(t, st)
	if settled.Facts["status"] != "RECEIVED" || settled.VersionToken == before.VersionToken {
		t.Fatalf("%v %s", settled.Facts, settled.VersionToken)
	}
	again := EventIn{Ref: ref, EventID: "ev-" + ref + "-0", Kind: "STATUS", Status: "NOT_RECEIVED", EffectiveAt: start, VisibleAt: start}
	if err := st.AddEvent(ctx, again); err != nil {
		t.Fatal(err)
	}
	if s := read(t, st); s.Facts["status"] != "RECEIVED" || s.VersionToken != settled.VersionToken {
		t.Fatalf("a redelivery changed the state: %v %s", s.Facts, s.VersionToken)
	}
}

// Two different events at the same effective time are ordered by event ID, whatever the order they were delivered in (A894).
func TestEqualTimesAreOrderedByEventIDNotByDelivery(t *testing.T) {
	ctx := context.Background()
	at := "2026-10-01T09:40:30Z"
	a := EventIn{Ref: ref, EventID: "ev-a", Kind: "STATUS", Status: "NOT_RECEIVED", EffectiveAt: at, VisibleAt: start}
	b := EventIn{Ref: ref, EventID: "ev-b", Kind: "STATUS", Status: "RECEIVED", EffectiveAt: at, VisibleAt: start}
	var got []any
	for _, order := range [][]EventIn{{a, b}, {b, a}} {
		st := open(t)
		for _, e := range order {
			if err := st.AddEvent(ctx, e); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := st.Advance(ctx, 60); err != nil {
			t.Fatal(err)
		}
		got = append(got, read(t, st).Facts["status"])
	}
	if got[0] != "RECEIVED" || got[1] != "RECEIVED" {
		t.Fatalf("ties go to the greater event ID in either delivery order: %v", got)
	}
}

// A894: every change of status moves the version.
func TestEveryStatusChangeMovesTheVersion(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	seen := map[string]bool{read(t, st).VersionToken: true}
	for i, status := range []string{"RECEIVED", "NOT_RECEIVED", "RECEIVED"} {
		e := EventIn{Ref: ref, EventID: "ev-step-" + string(rune('a'+i)), Kind: "STATUS", Status: status, EffectiveAt: "2026-10-01T09:40:0" + string(rune('1'+i)) + "Z", VisibleAt: start}
		if err := st.AddEvent(ctx, e); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Advance(ctx, 10); err != nil {
			t.Fatal(err)
		}
		s := read(t, st)
		if s.Facts["status"] != status || seen[s.VersionToken] {
			t.Fatalf("step %d: %v %s", i, s.Facts, s.VersionToken)
		}
		seen[s.VersionToken] = true
	}
}

// A927 (noema#1273): the destination's credit state and its independent settlement state. Every value is SYNTHETIC.
func TestTheDestinationStatesTheCreditAndTheSettlementSeparately(t *testing.T) {
	st := open(t)
	ctx := context.Background()
	s := read(t, st)
	if s.Facts["credit_state"] != "NOT_CREDITED" || s.Facts["settlement_state"] != "PENDING" || s.Facts["effective_at"] != s.Facts["status_effective_at"] {
		t.Fatalf("initial facts %v", s.Facts)
	}
	for i, c := range []struct{ status, credit, settlement string }{
		{"PENDING", "PENDING", "PENDING"},
		{"RECEIVED", "CREDITED", "SETTLED"},
		{"RECEIVED", "CREDITED", "REVERSAL_PENDING"},
		{"NOT_RECEIVED", "NOT_CREDITED", "REVERSED"},
	} {
		id := "ev-" + c.status + c.settlement
		if err := st.AddEvent(ctx, EventIn{Ref: ref, EventID: id, Kind: "STATUS", Status: c.status, SettlementState: c.settlement, EffectiveAt: fmt.Sprintf("2026-10-01T10:%02d:00Z", 2*i), VisibleAt: start}); err != nil {
			t.Fatalf("%v: %v", c, err)
		}
		got := read(t, st)
		if got.Facts["credit_state"] != c.credit || got.Facts["settlement_state"] != c.settlement {
			t.Errorf("%v: credit_state %v settlement_state %v", c, got.Facts["credit_state"], got.Facts["settlement_state"])
		}
		if err := st.AddEvent(ctx, EventIn{Ref: ref, EventID: id + "z", Kind: "STATUS", Status: "NOT_RECEIVED", EffectiveAt: fmt.Sprintf("2026-10-01T10:%02d:00Z", 2*i+1), VisibleAt: start}); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(t, st); got.Facts["final"] != false {
		t.Fatalf("NOT_RECEIVED is not final: %v", got.Facts)
	}
	if err := st.AddEvent(ctx, EventIn{Ref: ref, EventID: "ev-bad", Kind: "STATUS", Status: "RECEIVED", SettlementState: "MAYBE", EffectiveAt: start, VisibleAt: start}); err == nil {
		t.Fatal("an unknown settlement state was accepted")
	}
}
