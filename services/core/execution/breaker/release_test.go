package breaker_test

// CAP-01 (REQ-CAP-003): a call given back unsettled (Release) counts neither way. A released probe frees the half-open slot, so the next call may probe; a released call while closed
// adds nothing to the window; Done after Release, or Release after Done, changes nothing. SYNTHETIC; simulated clock.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestAReleasedProbeFreesTheHalfOpenSlot(t *testing.T) {
	clk := clock.NewManual(t0)
	b := newBreaker(t, clk, "0.5", 60, policy(2, time.Minute), nil)
	_ = call(t, b, false)
	_ = call(t, b, false)
	clk.Advance(2 * time.Minute)
	probe, err := b.Allow()
	if err != nil {
		t.Fatalf("no probe after the cooldown: %v", err)
	}
	if _, err := b.Allow(); err == nil {
		t.Fatal("a second call went through while the probe was in flight")
	}
	probe.Release()
	again, err := b.Allow()
	if err != nil {
		t.Fatalf("the released probe still holds the half-open slot: %v", err)
	}
	if b.State() != "HALF_OPEN" {
		t.Fatalf("state %s; a released probe decides nothing", b.State())
	}
	_ = again.Done(true)
	if b.State() != "CLOSED" {
		t.Fatalf("state %s; want CLOSED after the second probe succeeded", b.State())
	}
}

func TestAReleasedCallCountsNeitherWayAndOnlyTheFirstSettlementCounts(t *testing.T) {
	b := newBreaker(t, clock.NewManual(t0), "0.5", 60, policy(2, time.Minute), nil)
	for i := 0; i < 5; i++ {
		p, err := b.Allow()
		if err != nil {
			t.Fatal(err)
		}
		p.Release()
		_ = p.Done(false) // after Release: ignored
	}
	_ = call(t, b, false) // one real failure of one sample: below the minimum
	if b.State() != "CLOSED" {
		t.Fatalf("state %s; released calls were counted as failures", b.State())
	}
	p, _ := b.Allow()
	_ = p.Done(true)
	p.Release() // after Done: ignored
	if b.State() != "OPEN" {
		t.Fatalf("state %s; want OPEN at 1 failure of 2 samples (rate 0.5)", b.State())
	}
}
