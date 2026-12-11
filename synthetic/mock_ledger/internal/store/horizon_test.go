package store

// SYNTHETIC. A1031 (REQ-ENV-009, INV-37): the in-flight horizon holds up to the commit, not only up to the check (Codex on noema#1199).

import (
	"context"
	"testing"
	"time"
)

func TestTheClockCannotPassTheHorizonBetweenTheExpiryCheckAndTheCommit(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	advanced := make(chan error, 1)
	ranEarly := false
	st.hookAfterExpiry = func() { // set before the apply starts: the field is not synchronised
		go func() {
			_, err := st.Advance(ctx, InFlightHorizonSeconds+1)
			advanced <- err
		}()
		select {
		case err := <-advanced:
			ranEarly = true
			advanced <- err
		case <-time.After(500 * time.Millisecond): // an advance that has to wait for the commit is still waiting
		}
	}
	r, err := st.Apply(ctx, probe(1, "v1"))
	if err != nil || r.Result != "APPLIED" {
		t.Fatalf("it was inside the horizon when it was checked: %+v %v", r, err)
	}
	if ranEarly {
		t.Fatal("the clock passed the horizon after the expiry check, and the dispatch still landed")
	}
	select {
	case err := <-advanced:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the advance never ran after the commit")
	}
}

// A1117 (INV-37): a dispatch the clock has carried past its horizon can never land, so it is not in flight for find_effect; a younger dispatch of the same key still is.
func TestOnlyADispatchThatCanStillLandIsInFlight(t *testing.T) {
	st := newStore(t)
	ctx := context.Background()
	release := make(chan struct{})
	waiting := make(chan struct{}, 2)
	held := func() chan ApplyResult {
		out := make(chan ApplyResult, 1)
		r := probe(1, "v1")
		r.Wait = func() { waiting <- struct{}{}; <-release }
		go func() {
			res, err := st.Apply(ctx, r)
			if err != nil {
				t.Error(err)
			}
			out <- res
		}()
		<-waiting
		return out
	}
	find := func() string {
		f, err := st.FindEffect(ctx, probe(1, "v1").IdempotencyKey)
		if err != nil {
			t.Fatal(err)
		}
		return f.Result
	}
	old := held()
	if _, err := st.Advance(ctx, InFlightHorizonSeconds+1); err != nil {
		t.Fatal(err)
	}
	if got := find(); got != "ABSENT_AUTHORITATIVE" {
		t.Fatalf("only an expired dispatch is held: %s", got)
	}
	young := held()
	if got := find(); got != "NOT_YET_KNOWN" {
		t.Fatalf("a dispatch that can still land is held: %s", got)
	}
	close(release)
	a, b := <-old, <-young
	if b.Result != "APPLIED" {
		t.Fatalf("the dispatch inside its horizon: %+v", b)
	}
	if a.Result == "APPLIED" { // it answers REFUSED, or DUPLICATE if the young one committed first
		t.Fatalf("the expired dispatch was applied: %+v", a)
	}
}
