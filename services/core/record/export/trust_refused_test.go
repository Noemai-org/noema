package export_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/export"
)

// TRU-14 (A205 Q4; REQ-AUD-001; noema#355 item 1): the export refuses a case that holds an event type with no row (ErrUnmapped), so the type of a Trust refusal has one before any writer
// writes it. Its step is the decision's own, DECIDE: the fifteen steps stay as they are.
func TestATrustRefusalIsExportedAtTheDecisionStep(t *testing.T) {
	step, inCase, known := export.StepOf("TRUST_REFUSED")
	decision, _, _ := export.StepOf("DECISION_MADE")
	if !known || !inCase || step != "DECIDE" || step != decision {
		t.Fatalf("step %q, in a case %v, known %v; want DECIDE, the step of the decision (%q)", step, inCase, known, decision)
	}
}
