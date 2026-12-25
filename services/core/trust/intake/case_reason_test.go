package intake

// A2158, OD-P-313 (PERD 27.2; REQ-EXE-005, INV-02, INV-12, INV-19; SYNTHETIC): the reason of the case a continuation acts on comes from the CaseReasons port and from nowhere else, it is stored with the plan's
// inputs, and a case whose reason cannot be read is planned for nothing.

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type caseReasonFake struct {
	reason string
	err    error
	asked  []CaseReasonQuery
}

func (f *caseReasonFake) CaseReason(_ context.Context, q CaseReasonQuery) (string, error) {
	f.asked = append(f.asked, q)
	return f.reason, f.err
}

func caseReasonEv(t *testing.T, p CaseReasons, step *stepScope) *evaluation {
	t.Helper()
	ev := newEv(t, &fake{})
	ev.svc.CaseReasons, ev.step = p, step
	return ev
}

func forgedStep() *stepScope {
	return &stepScope{capabilityID: tCreateCap, facts: map[string]string{CaseIDFact: "case_1", CaseReasonFact: "FORGED"}}
}

func TestTheCasesReasonIsTheOnlySourceOfTheFactItNames(t *testing.T) {
	for name, c := range map[string]struct {
		port CaseReasons
		want string
	}{"the case's reason": {&caseReasonFake{reason: "FROM_THE_CASE"}, "FROM_THE_CASE"}, "none is needed": {&caseReasonFake{}, ""}, "no port": {nil, ""}} {
		ev := caseReasonEv(t, c.port, forgedStep())
		if err := ev.readCaseReason(context.Background()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		stored := ev.planInputs(1)
		for what, facts := range map[string]map[string]string{"the plan request": ev.planRequest().Facts, "the stored inputs": stored.Facts} {
			got, held := facts[CaseReasonFact]
			if got != c.want || held != (c.want != "") || facts[CaseIDFact] != "case_1" {
				t.Errorf("%s, %s: %v; want the reason %q", name, what, facts, c.want)
			}
		}
		if ev.step.facts[CaseReasonFact] != "FORGED" {
			t.Errorf("%s: the step's own facts were changed", name)
		}
	}
}

func TestACaseReasonThatCannotBeReadPlansNothing(t *testing.T) {
	down := errors.New("SYNTHETIC: unreadable")
	f := &caseReasonFake{reason: "HALF_READ", err: down}
	ev := caseReasonEv(t, f, forgedStep())
	if got := ev.t14(context.Background()); !reflect.DeepEqual(got, decide.FailStep(down)) || ev.late.plan != nil || ev.caseReason != "" {
		t.Errorf("T14 %+v, plan %v, reason %q; want the read's own failure, no plan and no reason", got, ev.late.plan, ev.caseReason)
	}
	if want := (CaseReasonQuery{TenantID: ev.intent.TenantID, SnapshotID: ev.snapshotID, CapabilityID: tCreateCap, CaseID: "case_1"}); len(f.asked) != 1 || f.asked[0] != want {
		t.Errorf("asked %+v; want once, %+v", f.asked, want)
	}
}

func TestAFirstEvaluationActsOnNoCaseAndAsksForNoReason(t *testing.T) {
	f := &caseReasonFake{reason: "X"}
	ev := caseReasonEv(t, f, nil)
	if err := ev.readCaseReason(context.Background()); err != nil || len(f.asked) != 0 || ev.caseReason != "" {
		t.Errorf("%v, asked %v, reason %q; want nothing asked", err, f.asked, ev.caseReason)
	}
}
