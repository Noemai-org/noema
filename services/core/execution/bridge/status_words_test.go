package bridge_test

// EXE-18 (A2036, A2035; REQ-EXE-003, REQ-EXE-002; INV-03, INV-19; US-19; SYNTHETIC): E7 reads the target's own status word. One the pack did not declare finished counts as open: the create finds
// it and stops, and a follow-up may go on. A finished one is the pack's word for that capability.

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// doneIsFinished is a pack that declares the one word for every capability of the test.
func doneIsFinished(t *testing.T, word string) func(string) packdoc.FinishedStatuses {
	t.Helper()
	f := packdoc.FinishedWords(word)
	return func(string) packdoc.FinishedStatuses { return f }
}

func createPasses(t *testing.T, r caseRevalidator, page ...adapters.CaseRecord) bool {
	t.Helper()
	r.Case = &recorder{page: adapters.CasePage{Complete: true, Items: page}}
	got, err := r.Revalidate(context.Background(), grant(), controller.PlanStep{CapabilityID: capCreate, Params: map[string]any{"transaction_ref": liveTarget, "epoch": int64(1)}})
	if err != nil {
		t.Fatal(err)
	}
	if !got.Passed && !sameFacts(got.ChangedFacts, []string{factOpenCases}) {
		t.Errorf("facts %v", got.ChangedFacts)
	}
	return got.Passed
}

func TestACreateStopsOnAnyStatusThatIsNotDeclaredFinished(t *testing.T) { // A2036: an unknown status never reads as "no open case"
	declared := caseRevalidator{Finished: doneIsFinished(t, "Done")}
	for name, tc := range map[string]struct {
		r        caseRevalidator
		finished string
		open     []string
	}{
		"nothing declared": {caseRevalidator{}, "CLOSED", []string{"OPEN", "ROUTED", "In progress", "closed", "CLOSED ", " ", "", "Done"}},
		"declared":         {declared, "Done", []string{"OPEN", "ROUTED", "In progress", "done", "Done ", " ", "", "CLOSED"}},
	} {
		for _, status := range tc.open {
			if createPasses(t, tc.r, ownRow(tc.finished, 1), ownRow(status, 1)) {
				t.Errorf("%s: a case in status %q of this epoch read as no open case", name, status)
			}
			if !createPasses(t, tc.r, ownRow(status, 2)) {
				t.Errorf("%s: a case in status %q of another epoch stopped the create", name, status)
			}
		}
		if !createPasses(t, tc.r, ownRow(tc.finished, 1)) {
			t.Errorf("%s: the finished case stopped the create", name)
		}
	}
}

func TestAFollowUpGoesOnUnlessTheCaseIsFinished(t *testing.T) { // A2036
	for _, capability := range []string{capRoute, capEvidence, capComplaint} {
		step := controller.PlanStep{CapabilityID: capability, Params: map[string]any{"case_id": "case_01"}}
		passes := func(f func(string) packdoc.FinishedStatuses, status string) bool {
			got, err := caseRevalidator{Case: &recorder{get: ownCase(status, "v7")}, Records: &recordsRecorder{cpage: adapters.ComplaintPage{Complete: true}}, Finished: f}.
				Revalidate(context.Background(), grant(), step)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Passed && !sameFacts(got.ChangedFacts, []string{factCaseStatus}) {
				t.Errorf("%s, %q: facts %v", capability, status, got.ChangedFacts)
			}
			return got.Passed
		}
		for status, want := range map[string]bool{"OPEN": true, "ROUTED": true, "In progress": true, "closed": true, "CLOSED": false, "": false} {
			if got := passes(nil, status); got != want {
				t.Errorf("%s, nothing declared, %q: passed %v, want %v", capability, status, got, want)
			}
		}
		for status, want := range map[string]bool{"CLOSED": true, "Done": false, "": false} {
			if got := passes(doneIsFinished(t, "Done"), status); got != want {
				t.Errorf("%s, Done declared, %q: passed %v, want %v", capability, status, got, want)
			}
		}
	}
}

func TestEachCapabilityIsJudgedByItsOwnPacksWords(t *testing.T) { // A1858, A2035
	var asked []string
	byCapability := func(id string) packdoc.FinishedStatuses {
		asked = append(asked, id)
		if id == capRoute {
			return packdoc.FinishedWords("Done")
		}
		return packdoc.FinishedStatuses{}
	}
	r := caseRevalidator{Case: &recorder{get: ownCase("Done", "v7")}, Finished: byCapability}
	for id, want := range map[string]bool{capRoute: false, capEvidence: true} {
		got, err := r.Revalidate(context.Background(), grant(), controller.PlanStep{CapabilityID: id, Params: map[string]any{"case_id": "case_01"}})
		if err != nil || got.Passed != want {
			t.Errorf("%s: %+v %v, want passed %v", id, got, err, want)
		}
	}
	if len(asked) == 0 {
		t.Error("the words were never asked for by capability")
	}
}
