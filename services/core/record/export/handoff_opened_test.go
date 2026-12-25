package export_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/export"
)

// EXE-18 (A1891; REQ-AUD-001): the export refuses a case that holds an event type with no row (ErrUnmapped), so the type has one before any writer writes it. PERD v1.42 §32.2 puts the type in the
// Outcome group, and Outcome reads it back to issue the verdict: its step is the verdict's.
func TestAnOpenedHandoffIsExportedAtTheVerdictStep(t *testing.T) {
	step, inCase, known := export.StepOf("HANDOFF_OPENED")
	verdict, _, _ := export.StepOf("VERDICT")
	if !known || !inCase || step != verdict {
		t.Fatalf("step %q, in a case %v, known %v; want the step of the verdict (%q)", step, inCase, known, verdict)
	}
}
