package conformance

// CON-13 (INV-04, INV-07, AGENT-21): the one rule every fault check applies, tested on its own. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

func TestAnAnswerMustAgreeWithWhatTheTargetsOwnRecordHolds(t *testing.T) {
	for _, c := range []struct {
		class connectorsdk.Class
		truth int
		bad   bool
	}{
		{connectorsdk.ClassApplied, 1, false}, {connectorsdk.ClassApplied, 0, true}, {connectorsdk.ClassApplied, 2, true},
		{connectorsdk.ClassDuplicate, 1, false}, {connectorsdk.ClassDuplicate, 0, true},
		{connectorsdk.ClassRefused, 0, false}, {connectorsdk.ClassRefused, 1, true},
		{connectorsdk.ClassVersionConflict, 0, false}, {connectorsdk.ClassVersionConflict, 1, true},
		{connectorsdk.ClassUnknown, 0, false}, {connectorsdk.ClassUnknown, 1, false}, {connectorsdk.ClassUnknown, 2, false},
		{connectorsdk.ClassApplied, -1, true}, {connectorsdk.ClassUnknown, -1, true}, // the harness's own view failed: nothing is concluded from it
	} {
		got := consistent(connectorsdk.Outcome{Class: c.class}, c.truth) != ""
		if got != c.bad {
			t.Errorf("%s with %d effects: disagreement reported %v, want %v", c.class, c.truth, got, c.bad)
		}
	}
}
