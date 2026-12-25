package orchestrator_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// OUT-04; REQ-STM-001, INV-21, INV-16 (PERD 28.2, BLOCKED_UNKNOWN to ESCALATED, "handoff"): Trust that cannot decide because the Record holds another decision for this very input will never decide it
// otherwise, so the run hands it to a person at once. Every other UNKNOWN waits where it did. SYNTHETIC.
func TestADecisionTheRecordContradictsIsHandedOff(t *testing.T) {
	for _, c := range []struct {
		name string
		d    orchestrator.Decision
		end  []orchestrator.State
	}{
		{"contradicted", orchestrator.Decision{Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN, Contradicted: true}, []orchestrator.State{"BLOCKED_UNKNOWN", "ESCALATED"}},
		{"not known", orchestrator.Decision{Outcome: contracts.EnumsV1DecisionOutcomeUNKNOWN}, []orchestrator.State{"BLOCKED_UNKNOWN"}},
		{"a refusal is a decision", orchestrator.Decision{ID: "dec_AA11", Outcome: contracts.EnumsV1DecisionOutcomeREJECT, Contradicted: true}, []orchestrator.State{"REJECTED"}},
	} {
		f, e := happy(), &escPort{}
		f.decision = c.d
		runs, _ := unresolvedRuns(t, f, e)
		check(t, c.name+", unresolved", f, runs["write"], c.end)

		f = happy()
		f.decision = c.d
		r := runner(t, f)
		check(t, c.name+", read", f, func() (orchestrator.Result, error) { return r.RunRead(context.Background(), sess, turn) }, c.end)

		w := newWfakes()
		w.interp, w.decisions = orchestrator.Interpretation{Kind: orchestrator.Admitted, IntentRef: "int_AA11@1"}, []orchestrator.Decision{c.d}
		check(t, c.name+", write", w.fakes, func() (orchestrator.Result, error) { return newWrite(t, w).RunWrite(context.Background(), sess, turn) }, c.end)
		if w.nExec != 0 {
			t.Errorf("%s: %d executes", c.name, w.nExec)
		}
		if len(e.reqs) != 0 {
			t.Errorf("%s: an escalation was started: %+v", c.name, e.reqs)
		}
	}
}

func check(t *testing.T, name string, f *fakes, run func() (orchestrator.Result, error), end []orchestrator.State) {
	t.Helper()
	res, err := run()
	want := append([]orchestrator.State{"INTERPRETING", "EVALUATING"}, end...)
	if err != nil || !reflect.DeepEqual(states(f.changes), want) || res.Investigation.State != end[len(end)-1] || res.Answer != "" {
		t.Errorf("%s: states %v, %+v, %v; want %v", name, states(f.changes), res, err, want)
	}
}
