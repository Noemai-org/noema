package settings_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/console/settings"
)

// A2307, A2308 (UI-08): the setting that bounds one read of the actions list is NOEMA_CONSOLE_ACTION_SCAN_MAX.
// It is required (no default) and the old name is not read. All values are SYNTHETIC (bench 500).
func TestTheActionScanMaxIsRequiredUnderItsNewNameAndTheOldNameIsNotRead(t *testing.T) {
	const newName, oldName = "NOEMA_CONSOLE_ACTION_SCAN_MAX", "NOEMA_CONSOLE_CASE_SCAN_MAX"
	m := bench()
	for k := range m {
		if k == oldName {
			delete(m, k)
		}
	}
	m[newName] = "500"
	s, err := settings.Load(get(m))
	if err != nil {
		t.Fatalf("the new name alone must load: %v", err)
	}
	if s.ActionScanMax != 500 {
		t.Fatalf("the new name was not read: %d", s.ActionScanMax)
	}

	delete(m, newName)
	m[oldName] = "500"
	_, err = settings.Load(get(m))
	if err == nil {
		t.Fatal("the old name alone must not satisfy the setting")
	}
	if !strings.Contains(err.Error(), newName) {
		t.Fatalf("the error must name the new setting: %v", err)
	}
}
