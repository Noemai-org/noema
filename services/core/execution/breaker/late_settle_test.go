package breaker_test

// CAP-01 (REQ-CAP-003; SR2 on noema#1548, condition 4): a call allowed before the circuit changed its state and settled after says nothing about the state it changed to. SYNTHETIC; simulated clock.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/breaker"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

func TestACallAllowedBeforeAChangeAndSettledAfterItChangesNothing(t *testing.T) {
	clk := clock.NewManual(t0)
	var changes []breaker.State
	b := newBreaker(t, clk, "0.5", 600, policy(2, time.Minute), func(_, to breaker.State) error { changes = append(changes, to); return nil })
	late := make([]*breaker.Permit, 6)
	for i := range late {
		p, err := b.Allow()
		if err != nil {
			t.Fatal(err)
		}
		late[i] = p
	}
	_ = call(t, b, false)
	_ = call(t, b, false) // the circuit opens at t0
	clk.Advance(59 * time.Second)
	for _, p := range late[:3] { // enough late failures to open a circuit
		if err := p.Done(false); err != nil {
			t.Fatal(err)
		}
	}
	if len(changes) != 1 || !b.OpenSince().Equal(t0) {
		t.Fatalf("changes %v, open since %v; late failures must not open the open circuit again", changes, b.OpenSince())
	}
	clk.Advance(time.Second)
	if err := call(t, b, true); err != nil {
		t.Fatalf("the cooldown of the opening is over: %v; late failures must not make it longer", err)
	}
	for _, p := range late[3:] {
		if err := p.Done(false); err != nil {
			t.Fatal(err)
		}
	}
	if b.State() != breaker.Closed {
		t.Fatalf("state %s; failures from before the target recovered opened the circuit again", b.State())
	}
}
