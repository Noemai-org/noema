package tripwire_test

// EXE-13 (REQ-EXE-008; INV-21; AGENTS section 7 "no unbounded growth"; EL's finding 3 on noema#1571): the observer's only reading of time is its injected clock. An event stamped later than the
// observer's now must not live longer than the window, counted or held. Every value is SYNTHETIC (AGENT-25).

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/tripwire"
)

func TestAnEventStampedInTheFutureIsNotCountedOrHeldPastItsWindow(t *testing.T) {
	o, clk := newObserver(t, rule("r", 1, 1, window))
	if err := o.Observe(tripwire.Event{TenantID: synTenant, Signal: tripwire.SignalStaleVersionRejections, Capability: "syn.cap.alpha", Principal: "usr_synth0001", At: clk.Now().Add(24 * time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got := ids(o.Firings()); len(got) != 1 || got[0] != "r" {
		t.Fatalf("the event, taken as of now, fired %v; want the rule once", got)
	}
	clk.Advance(2 * time.Minute) // two windows later
	if got := o.Firings(); len(got) != 0 {
		t.Errorf("two windows later a future-stamped event still fires %v", ids(got))
	}
	if n := o.Held(); n != 0 {
		t.Errorf("two windows later the observer still holds %d events", n)
	}
}
