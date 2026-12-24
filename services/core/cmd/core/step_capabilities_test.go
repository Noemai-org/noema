package main

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// The ids of the shipped pack's steps, for the tests' own SYNTHETIC input and for what they expect. The code under test takes each from the pack (EXE-16, A1893).
var (
	tstCreate    = firstPackID("cap.create_escalation_case")
	tstRoute     = firstPackID("cap.route_to_internal_owner")
	tstEvidence  = firstPackID("cap.record_investigation_evidence")
	tstComplaint = firstPackID("cap.log_complaint_reference")
)

var tstSteps = stepCapabilities{Create: tstCreate, Route: tstRoute, Evidence: tstEvidence}

// noDeliverers is a deployment whose packs hand nothing over by a step.
func noDeliverers() ([]string, error) { return nil, nil }

// tstDeliverers is the capabilities the shipped pack hands a matter over with.
func tstDeliverers(t *testing.T) []string {
	t.Helper()
	d, err := deliverersOf([][]byte{wpPackBytes(t)})
	if err != nil || len(d) == 0 {
		t.Fatalf("deliverers %v, %v", d, err)
	}
	return d
}

// packOf is a pack source of the shipped pack with these bytes: a SYNTHETIC variant built in the test.
func packOf(t *testing.T, raw []byte) PackSource {
	t.Helper()
	p, err := trustpack.LoadVerified(raw, tiVerified(t).ActionGraphs)
	if err != nil {
		t.Fatal(err)
	}
	return func(Env) (*trustpack.Pack, error) { return p, nil }
}
