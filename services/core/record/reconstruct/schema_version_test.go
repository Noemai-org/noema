package reconstruct_test

// R36 (the Architect's ruling of 2 Jan 2027; REQ-AUD-003, AGENT-15, INV-02; noema#1797): the view writes the reconstruction major that carries all of its events and payloads, which is 7.0 now that
// reconstruction.v7 binds DECISION_MADE and SIGNING_OUTAGE_RECOVERED to their payloads. Events are never dropped to keep an older major: that would lose evidence.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
)

func TestTheViewWritesTheMajorThatCarriesAllItsEvents(t *testing.T) {
	if reconstruct.SchemaVersion != "7.0" {
		t.Fatalf("the view writes %q, want 7.0 (reconstruction.v7 is the major that carries the decision and the outage payloads it serves)", reconstruct.SchemaVersion)
	}
}
