package settings_test

// UI-08 (REQ-UI-003, REQ-TRU-017; AGENT-16; O9 of docs#485; A2381): the bound of the operator's words on a decision on a held action is the enterprise's value and has no default. The setting is optional as
// a whole, as the ops process's is: without it the console serves no hold route; with it, it must be a whole positive number. Values here are SYNTHETIC test values, never a recommendation.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/console/settings"
)

func TestWithoutTheHeldReasonBoundThereIsNoBoundAndNoDefault(t *testing.T) {
	m := bench()
	delete(m, settings.EnvHeldReasonMax)
	s, err := settings.Load(get(m))
	if err != nil {
		t.Fatalf("the console must start without the control on a held action: %v", err)
	}
	if s.HeldReasonMax != 0 {
		t.Errorf("a bound of %d was invented", s.HeldReasonMax)
	}
}

func TestTheHeldReasonBoundIsReadAsGivenAndOnlyAWholePositiveNumberIsAccepted(t *testing.T) {
	m := bench()
	m[settings.EnvHeldReasonMax] = "300"
	s, err := settings.Load(get(m))
	if err != nil || s.HeldReasonMax != 300 {
		t.Fatalf("%d %v", s.HeldReasonMax, err)
	}
	for _, bad := range []string{"0", "-1", "1.5", "1e3", "abc", " 5", "5 ", "0x10", "99999999999", "05", "1000000"} {
		m := bench()
		m[settings.EnvHeldReasonMax] = bad
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%s=%q accepted", settings.EnvHeldReasonMax, bad)
		}
	}
}

func TestTheHeldReasonBoundIsNotOneOfTheRequiredSettings(t *testing.T) { // an unset optional setting must not stop a console that has no such control
	for _, n := range settings.Names() {
		if n == settings.EnvHeldReasonMax {
			t.Error("the bound is listed as required")
		}
	}
}
