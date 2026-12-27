package main

// The ids of the four work-item writes. The shipped pack has none of them (A2309): the frozen SYNTHETIC pack with work items does (workitems_fixture_test.go), and the handoff tests use them as the id of a
// write that Trust hands over.
var (
	tstCreate    = firstPackID("cap.create_escalation_case")
	tstRoute     = firstPackID("cap.route_to_internal_owner")
	tstEvidence  = firstPackID("cap.record_investigation_evidence")
	tstComplaint = firstPackID("cap.log_complaint_reference")
)

// noDeliverers is a deployment whose packs hand nothing over by a step.
func noDeliverers() ([]string, error) { return nil, nil }
