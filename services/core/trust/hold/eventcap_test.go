package hold_test

// TRU-14 (A2381 O4, Founder ruling of 1 Jan 2027; REQ-TRU-010, REQ-STM-001): the held-event cap is a configuration field with no default in code.
// Every number below is SYNTHETIC and belongs to the test; the deployment injects the Founder's value once it is decided (AGENT-16, AGENT-28).

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/hold"
)

func TestEventLimitWithNoValueIsRefusedAndNeverDefaulted(t *testing.T) {
	for _, l := range []hold.EventLimits{{}, {MaxEventsPerHold: 0}, {MaxEventsPerHold: -1}} {
		if err := l.Validate(); !errors.Is(err, hold.ErrLimitNotSet) {
			t.Fatalf("limit %+v: want ErrLimitNotSet, got %v", l, err)
		}
		if d := hold.AdmitEvent(l, 0); d.Admitted || d.Reason != hold.ReasonEventCapFull {
			t.Fatalf("limit %+v: an unset cap admitted an event: %+v", l, d)
		}
	}
}

func TestAnEventIsAdmittedBelowTheCapAndRefusedAtIt(t *testing.T) {
	l := hold.EventLimits{MaxEventsPerHold: 3} // SYNTHETIC
	for held, want := range map[int]bool{0: true, 2: true, 3: false, 4: false} {
		d := hold.AdmitEvent(l, held)
		if d.Admitted != want {
			t.Fatalf("held %d: admitted=%v want %v", held, d.Admitted, want)
		}
		if !want && d.Reason != hold.ReasonEventCapFull {
			t.Fatalf("held %d: reason %q", held, d.Reason)
		}
		if want && d.Reason != "" {
			t.Fatalf("held %d: an admitted event carries a reason %q", held, d.Reason)
		}
	}
}

func TestANegativeCountAdmitsNothing(t *testing.T) {
	if d := hold.AdmitEvent(hold.EventLimits{MaxEventsPerHold: 3}, -1); d.Admitted {
		t.Fatalf("a negative count admitted an event: %+v", d)
	}
}
