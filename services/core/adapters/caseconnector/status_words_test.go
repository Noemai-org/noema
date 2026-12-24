package caseconnector_test

// EXE-16, EXE-18 (A2035, A2036, A1860; REQ-EXE-003, REQ-EXE-011; INV-03, INV-19; SYNTHETIC): which statuses of the case system are finished is the serving pack's word, and every other status counts as
// open. The generic path judges each status exactly as the old one does, over a client that passes the target's own words on.

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// verdictOf is what a revalidator says about one capability while the target holds the record and lists the rows.
func verdictOf(r controller.Revalidator, capability string) (passed bool, changed []string, failed bool) {
	params := paramsOf(capability)
	if _, ok := params["epoch"]; ok {
		params["epoch"] = "2"
	}
	g := controller.Grant{TenantID: tenant, PrincipalID: principal, CapabilityID: capability, TargetRef: subject}
	rev, err := r.Revalidate(context.Background(), g, controller.PlanStep{CapabilityID: capability, Params: params})
	return rev.Passed, rev.ChangedFacts, err != nil
}

func TestEveryStatusIsJudgedByThePacksWordsOnBothPaths(t *testing.T) {
	statuses := []string{"OPEN", "ROUTED", "CLOSED", "In progress", "closed", "CLOSED ", " ", "", "Done", "done", "Declined"}
	for name, words := range map[string]packdoc.FinishedStatuses{"nothing declared": {}, "two words declared": packdoc.FinishedWords("Done", "Declined"), "an open word declared": packdoc.FinishedWords("ROUTED")} {
		passes, stops := map[string]int{}, map[string]int{}
		for _, status := range statuses {
			h := wholeHeld()
			h.record.Status, h.cases.Items[0].Status = status, status
			h.complaints.Items = nil
			sys := system(h)
			sys.Finished = words
			old := bridge.CaseRevalidator{Case: h, Records: h, Finished: func(string) packdoc.FinishedStatuses { return words }}
			generic := bridge.ConnectorRevalidator{Table: packTable(t), Scope: scopeOf(t, sys), Unread: caseconnector.Unread()}
			for _, capability := range capabilities {
				aPassed, aChanged, aFailed := verdictOf(old, capability)
				bPassed, bChanged, bFailed := verdictOf(generic, capability)
				if aPassed != bPassed || aFailed != bFailed || !reflect.DeepEqual(aChanged, bChanged) {
					t.Errorf("%s, %s, status %q: old passed %v %v failed %v; generic passed %v %v failed %v", name, capability, status, aPassed, aChanged, aFailed, bPassed, bChanged, bFailed)
				}
				finished := words.Has(status)
				want := !finished && status != "" // a follow-up goes on
				if capability == bridge.CapCreateEscalationCase {
					want = finished // the listed case is over, so the subject has no open one
				}
				if bPassed != want || bFailed {
					t.Errorf("%s, %s, status %q: generic passed %v failed %v, want passed %v", name, capability, status, bPassed, bFailed, want)
				}
				if bPassed {
					passes[capability]++
				} else {
					stops[capability]++
				}
			}
		}
		for _, capability := range capabilities {
			if passes[capability] == 0 || stops[capability] == 0 {
				t.Errorf("%s, %s: %d passes and %d stops, so one of them is not proved", name, capability, passes[capability], stops[capability])
			}
		}
	}
}

// One finished case beside one in a word nobody declared: the second is open, whatever the order (INV-19: an unknown word is never "no open case").
func TestAnUnknownStatusBesideAFinishedOneStillStopsTheCreate(t *testing.T) {
	for _, order := range [][]string{{"CLOSED", "In progress"}, {"In progress", "CLOSED"}} {
		h := wholeHeld()
		h.cases.Items = nil
		for _, status := range order {
			row := ownCase()
			row.Status = status
			h.cases.Items = append(h.cases.Items, row)
		}
		passed, changed, failed := verdictOf(bridge.ConnectorRevalidator{Table: packTable(t), Scope: scopeOf(t, system(h)), Unread: caseconnector.Unread()}, bridge.CapCreateEscalationCase)
		if passed || failed || !reflect.DeepEqual(changed, []string{bridge.FactOpenCases}) {
			t.Errorf("%v: passed %v, changed %v, failed %v; want open_cases changed", order, passed, changed, failed)
		}
	}
}
