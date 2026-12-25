package admissionsport_test

import (
	"testing"

	admissionsport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/admissions"
)

// AMB-04 (REQ-AMB-007, INV-02): that the recorded input was spoken reaches the orchestrator's port as the Record's reader reported it.
func TestThatTheInputWasSpokenIsPassedOnAsTheReaderReportedIt(t *testing.T) {
	for _, spoken := range []bool{true, false} {
		f := foundFor("ten_aa")
		f.Spoken = spoken
		got, err := admissionsport.Port{Reader: &fakeReader{found: f}}.Lookup(ctx(t), sess, ref)
		if err != nil || got.Spoken != spoken {
			t.Errorf("spoken %v: got %+v (%v)", spoken, got, err)
		}
	}
}
