package verdictlifecycle_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/verdictlifecycle"
)

// REC-14 (c) (REQ-AUD-001; INV-04, INV-07, INV-20): CONTRADICTORY never becomes success. It is no verdict, so the table gives it no row; and from the states a contradiction leads to (Trust escalates
// it or fails closed as UNKNOWN; Outcome's contradictory reads are the verdict UNKNOWN) no path of the machine reaches COMPLETED without a fresh decision (EVALUATING) or a verdict (the two awaiting states).
func TestAContradictoryStateNeverReachesCompletedWithoutAFreshDecisionOrAVerdict(t *testing.T) {
	starts := []orchestrator.State{"ESCALATING", "BLOCKED_UNKNOWN"}
	for _, r := range verdictlifecycle.Rows() {
		if r.Verdict == "CONTRADICTORY" || r.Verdict == "CONTRADICTORY_STATE" {
			t.Errorf("the table reads %s as a verdict: %+v", r.Verdict, r)
		}
		if r.Verdict == "UNKNOWN" {
			if r.Success {
				t.Errorf("UNKNOWN is success: %+v", r)
			}
			starts = append(starts, r.To)
		}
	}
	if len(starts) != 4 {
		t.Fatalf("starts %v, want the two decisions and the two UNKNOWN rows", starts)
	}
	tbl := machine(t)
	judged := map[orchestrator.State]bool{"EVALUATING": true, "AWAITING_VERIFICATION": true, "AWAITING_EXTERNAL_OUTCOME": true}
	for _, start := range starts {
		seen := map[orchestrator.State]bool{start: true}
		for queue := []orchestrator.State{start}; len(queue) > 0; queue = queue[1:] {
			for _, to := range tbl.States() {
				if seen[to] || judged[to] || !tbl.Allowed(queue[0], to) {
					continue
				}
				if to == "COMPLETED" || to == "EXPLAINING" {
					t.Errorf("%s reaches %s through %s with no fresh decision and no verdict", start, to, queue[0])
				}
				seen[to] = true
				queue = append(queue, to)
			}
		}
	}
}
