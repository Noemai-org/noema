package caseconnector_test

// EXE-16, EVD-07 (INV-17, INV-19, INV-37; REQ-EXE-003, REQ-CAP-007; SYNTHETIC): a list that says it is whole and also names a next page contradicts itself. It proves no absence and no "exactly one", on both paths.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func contradictory(h *held) {
	h.cases.NextCursor, h.evidence.NextCursor, h.complaints.NextCursor = "p2", "p2", "p2"
}

func TestAWholeListThatNamesANextPageProvesNothingOnBothPaths(t *testing.T) {
	for _, capability := range []string{CapCreateEscalationCase, CapLogComplaintReference} { // the two that rest on an absence
		for _, whole := range []bool{true, false} {
			h := wholeHeld()
			h.cases.Items, h.complaints.Items = nil, nil // nothing listed: with a whole list both would pass
			if !whole {
				contradictory(h)
			}
			for path, r := range map[string]controller.Revalidator{"old": CaseRevalidator{Case: h, Records: h}, "generic": bridge.ConnectorRevalidator{Table: packTable(t), Scope: scopeOf(t, system(h)), Unread: caseconnector.Unread()}} {
				if passed, changed, failed := verdictOf(r, capability); passed != whole || failed == whole {
					t.Errorf("%s, %s, whole %v: passed %v %v, failed %v", path, capability, whole, passed, changed, failed)
				}
			}
		}
	}
	for _, capability := range []string{CapCreateEscalationCase, CapRecordInvestigationEvidence, CapLogComplaintReference} { // found through a list; a route is found on the case itself
		h := wholeHeld()
		contradictory(h)
		if result, ref := find(t, h, capability, principal, subject, key); result != "NOT_YET_KNOWN" || ref != "" {
			t.Errorf("%s: %s %q; a page that contradicts itself finds nothing", capability, result, ref)
		}
	}
}
