package export_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/export"
)

// EXE-13 (REQ-AUD-001, INV-22): a tripwire's firing is a system-level event of the tenant, not a case's: the export knows it and leaves it out, so a Record that holds one can still be exported.
func TestATripwiresFiringIsAKnownSystemEvent(t *testing.T) {
	if step, inCase, known := export.StepOf("TRIPWIRE_FIRED"); step != "" || inCase || !known {
		t.Fatalf("step %q, in a case %v, known %v; want a known system-level type", step, inCase, known)
	}
}
