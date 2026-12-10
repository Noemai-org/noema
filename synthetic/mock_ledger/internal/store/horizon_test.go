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
