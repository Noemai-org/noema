package settings_test

// UI-08 (R20 of 2 Jan 2027 and the Founder's configuration decision of the same day; REQ-UI-003; AGENT-16): the page size of the operator's list of open holds is the enterprise's value and has no default. The setting
// is optional as a whole: without it the console serves no list; with it, it must be a whole positive number. Values here are SYNTHETIC test values, never a recommendation.

import (
	"testing"
	"time"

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
	for _, bad := range []string{"0", "-1", "1.5", "1e3", "abc", " 5", "5 ", "0x10", "99999999999", "05", "1000000"} {
		m := bench()
		m[settings.EnvHoldPageSize], m[settings.EnvHoldPageMax], m[settings.EnvHoldCursorTTLSeconds], m[settings.EnvHoldCursorKeyFile] = bad, "11", "90", "/run/synthetic/k"
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("%s=%q accepted", settings.EnvHoldPageSize, bad)
		}
	}
}

// R27 (2 Jan 2027): the list is one piece. The page size, the largest page, the cursor life and the cursor key are given together or none; a value is never made up for one that is missing.
func TestTheHoldListSettingsAreGivenTogetherOrNone(t *testing.T) {
	all := map[string]string{settings.EnvHoldPageSize: "7", settings.EnvHoldPageMax: "11", settings.EnvHoldCursorTTLSeconds: "90", settings.EnvHoldCursorKeyFile: "/run/synthetic/hold_cursor_key"}
	m := bench()
	for k, v := range all {
		m[k] = v
	}
	s, err := settings.Load(get(m))
	if err != nil || s.HoldPageSize != 7 || s.HoldPageMax != 11 || s.HoldCursorTTL != 90*time.Second || s.HoldCursorKeyFile != "/run/synthetic/hold_cursor_key" {
		t.Fatalf("%+v %v", s, err)
	}
	for missing := range all {
		m := bench()
		for k, v := range all {
			if k != missing {
				m[k] = v
			}
		}
		if _, err := settings.Load(get(m)); err == nil {
			t.Errorf("the console started without %s", missing)
		}
	}
	m = bench()
	for k, v := range all {
		m[k] = v
	}
	m[settings.EnvHoldPageMax] = "6" // the largest page below the page size
	if _, err := settings.Load(get(m)); err == nil {
		t.Error("a largest page below the page size was accepted")
	}
}

func TestTheHoldPageSizeIsNotOneOfTheRequiredSettings(t *testing.T) {
	for _, n := range settings.Names() {
		if n == settings.EnvHoldPageSize {
			t.Error("the page size is listed as required")
		}
	}
}
