package rowreader_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// A1949 (INV-04, INV-14): a pack that opens no target has no target row. Its receipts are never read as one, not even a receipt that names no capability.
func TestAPackThatOpensNoTargetNeverShowsOne(t *testing.T) {
	for _, capability := range []string{caseCap, ""} {
		rows := goodRows()
		rows.Executions[0].CapabilityID = capability
		f := newWorld(t, rows, func(c *rowreader.Config) { c.CaseCapability, c.OpensNoTarget = "", true }).facts(t)
		for _, x := range f.Facts {
			if x.Kind == "case.ref" && x.FactStatus == contracts.ExplanationFactsV3FactsItemFactStatusKNOWN {
				t.Errorf("capability %q: the facts show the target %q", capability, x.ValueMasked)
			}
		}
	}
}
