package settings_test

// UI-08 (R20 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003; AGENT-16): the page size of the operator's list of open holds is the enterprise's value and has no default. The setting
// is optional as a whole: without it the console serves no list; with it, it must be a whole positive number. Values here are SYNTHETIC test values, never a recommendation.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/console/settings"
)

func TestWithoutTheHoldPageSizeThereIsNoSizeAndNoDefault(t *testing.T) {
	m := bench()
	delete(m, settings.EnvHoldPageSize)
	s, err := settings.Load(get(m))
	if err != nil {
		t.Fatalf("the console must start without the list of holds: %v", err)
	}
	if s.HoldPageSize != 0 {
		t.Errorf("a page size of %d was invented", s.HoldPageSize)
	}
}

func TestTheHoldPageSizeIsReadAsGivenAndOnlyAWholePositiveNumberIsAccepted(t *testing.T) {
	m := bench()
	m[settings.EnvHoldPageSize] = "7"
	s, err := settings.Load(get(m))
	if err != nil || s.HoldPageSize != 7 {
		t.Fatalf("%d %v", s.HoldPageSize, err)
	}
	for _, bad := range []string{"0", "-1", "1.5", "1e3", "abc", " 5", "5 ", "0x10", "99999999999", "05", "1000000"} {
		m := bench()
		m[settings.EnvHoldPageSize] = bad
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%s=%q accepted", settings.EnvHoldPageSize, bad)
		}
	}
}

func TestTheHoldPageSizeIsNotOneOfTheRequiredSettings(t *testing.T) {
	for _, n := range settings.Names() {
		if n == settings.EnvHoldPageSize {
			t.Error("the page size is listed as required")
		}
	}
}
