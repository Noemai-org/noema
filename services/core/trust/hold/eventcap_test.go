package hold_test

// TRU-14 (A2381 O4, Founder ruling of 1 Jan 2027; REQ-TRU-010, REQ-STM-001): the held-event cap is a configuration field with no default in code.
// Every number below is SYNTHETIC and belongs to the test; the deployment injects the Founder's value once it is decided (AGENT-16, AGENT-28).

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/hold"
)

func TestEventLimitWithNoValueIsRefusedAndNeverDefaulted(t *testing.T) {
	for _, l := range []hold.EventLimits{{}, {MaxEventsPerHold: 0, MaxEventsPerTenant: 5}, {MaxEventsPerHold: -1, MaxEventsPerTenant: 5}, {MaxEventsPerHold: 3}, {MaxEventsPerHold: 3, MaxEventsPerTenant: -1}} {
		if err := l.Validate(); !errors.Is(err, hold.ErrLimitNotSet) {
			t.Fatalf("limit %+v: want ErrLimitNotSet, got %v", l, err)
		}
		if d := hold.AdmitEvent(l, 0, 0); d.Admitted || d.Reason != hold.ReasonEventCapFull {
			t.Fatalf("limit %+v: an unset cap admitted an event: %+v", l, d)
		}
	}
}

func TestAnEventIsAdmittedBelowTheCapAndRefusedAtIt(t *testing.T) {
	l := hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 10} // SYNTHETIC
	for held, want := range map[int]bool{0: true, 2: true, 3: false, 4: false} {
		d := hold.AdmitEvent(l, held, 0)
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
	if d := hold.AdmitEvent(hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 10}, -1, 0); d.Admitted {
		t.Fatalf("a negative count admitted an event: %+v", d)
	}
}

// Founder configuration decision of 2 Jan 2027: a terminal event is exempt from the cap, so a full hold can always be closed; every other event is refused at the cap.
func TestATerminalEventIsAdmittedAtAndOverTheCap(t *testing.T) {
	l := hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 10} // SYNTHETIC
	for _, ty := range []string{"HOLD_RELEASED", "HOLD_REFUSED", "HOLD_EXPIRED"} {
		for _, held := range []int{3, 4, 1000} {
			if d := hold.AdmitEventOf(l, held, 0, ty); !d.Admitted {
				t.Errorf("%s at %d held events was refused: %+v", ty, held, d)
			}
		}
	}
	for _, ty := range []string{"ACTION_HELD", "HOLD_DECISION_RECORDED", "POLICY_EVALUATED", ""} {
		if d := hold.AdmitEventOf(l, 3, 0, ty); d.Admitted || d.Reason != hold.ReasonEventCapFull {
			t.Errorf("%q at the cap was admitted: %+v", ty, d)
		}
		if d := hold.AdmitEventOf(l, 2, 0, ty); !d.Admitted {
			t.Errorf("%q below the cap was refused: %+v", ty, d)
		}
	}
}

// An unset cap still admits a terminal event (a hold must be closable) and refuses every other event.
func TestWithNoCapASetTerminalEventIsStillAdmittedAndNothingElse(t *testing.T) {
	if d := hold.AdmitEventOf(hold.EventLimits{}, 0, 0, "HOLD_RELEASED"); !d.Admitted {
		t.Errorf("a terminal event was refused for want of a cap: %+v", d)
	}
	if d := hold.AdmitEventOf(hold.EventLimits{}, 0, 0, "HOLD_DECISION_RECORDED"); d.Admitted {
		t.Errorf("a non-terminal event was admitted with no cap: %+v", d)
	}
	if d := hold.AdmitEventOf(hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 10}, -1, 0, "HOLD_RELEASED"); d.Admitted {
		t.Errorf("a negative count admitted an event: %+v", d)
	}
}

// R28 of 2 Jan 2027: the reasons are core codes of enums.v8, in upper case; the lower-case words are gone.
func TestTheHoldReasonsAreCoreCodesOfEnumsV8(t *testing.T) {
	raw, err := os.ReadFile("../../../../contracts/schemas/enums.v8.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range []string{hold.ReasonCeilingFull, hold.ReasonEventCapFull} {
		if !strings.Contains(string(raw), `"`+code+`"`) {
			t.Errorf("%s is not a code of enums.v8", code)
		}
	}
	if hold.ReasonCeilingFull != "HOLD_CEILING_FULL" || hold.ReasonEventCapFull != "HOLD_EVENT_CAP_FULL" {
		t.Errorf("reasons %q %q", hold.ReasonCeilingFull, hold.ReasonEventCapFull)
	}
}

// R35 and the Founder values of 2 Jan 2027: the events of all the tenant's open holds are capped too, and the terminal events stay exempt from that cap.
func TestTheTenantCapRefusesAtItAndSparesTheTerminalEvents(t *testing.T) {
	l := hold.EventLimits{MaxEventsPerHold: 3, MaxEventsPerTenant: 10} // SYNTHETIC
	if d := hold.AdmitEventOf(l, 1, 9, "PROPOSAL_DEDUPLICATED"); !d.Admitted {
		t.Errorf("below the tenant cap: %+v", d)
	}
	if d := hold.AdmitEventOf(l, 1, 10, "PROPOSAL_DEDUPLICATED"); d.Admitted || d.Reason != hold.ReasonEventCapFull {
		t.Errorf("at the tenant cap: %+v", d)
	}
	if d := hold.AdmitEventOf(l, 1, 10, "HOLD_EXPIRED"); !d.Admitted {
		t.Errorf("a terminal event at the tenant cap: %+v", d)
	}
	if d := hold.AdmitEventOf(l, 1, -1, "PROPOSAL_DEDUPLICATED"); d.Admitted {
		t.Errorf("a negative tenant count admitted an event: %+v", d)
	}
}
