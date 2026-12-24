package main

// STM-04, the card's 5xx fault on the create write (REQ-EXE-005, REQ-EXE-006, REQ-RCV-002; INV-04, INV-07, AGENT-07, AGENT-08, AGENT-12), over the stack of rcv04_g2_partial_test.go: the
// workflow EscalateCase in the Temporal SDK's test environment with the real Execution, read-back and Outcome ports, a migrated PostgreSQL, and the synthetic case target's own binary, whose own
// FaultPlan answers the create with a 503. All data is SYNTHETIC (AGENT-25).

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// createFaultPlan faults the first create_case with a 503, before or after the target commits it.
func createFaultPlan(t *testing.T, afterCommit bool) []byte {
	t.Helper()
	var plan map[string]any
	if err := json.Unmarshal(g2pRoutePlan(t), &plan); err != nil {
		t.Fatal(err)
	}
	plan["fault_plan_id"] = "fp_stm04_create_5xx_v1"
	plan["faults"] = []any{map[string]any{"target": "mock-case", "operation": "create_case", "match": map[string]any{"nth_call": 1}, "effect": "HTTP_5XX",
		"params": map[string]any{"status": 503, "after_commit": afterCommit}}}
	out, err := json.Marshal(plan)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// A 5xx on the create says nothing of the case: the receipt is OUTCOME_UNKNOWN and the create is dispatched once, whether the target had committed it or not. Only Outcome's verdict by the key
// decides what follows: NOT ACHIEVED stops the case, ACHIEVED goes on without a second create.
func TestSTM04A5xxOnTheCreateIsUnknownAndIsNeverCreatedAgain(t *testing.T) {
	for _, c := range []struct {
		name                    string
		afterCommit             bool
		status, reason, verdict string
		dispatches, cases       int
		investigation           string // after the watch's sweep: a create that was verified hands the matter over; one that was not leaves the item for an operator to open (A1869, A2048)
	}{
		{"before the target commits", false, workflows.StatusStopped, workflows.ReasonCreateNotAchieved, "NOT_ACHIEVED", 1, 0, "ESCALATING"},
		{"after the target commits", true, workflows.StatusVerified, "", workflows.VerdictAchieved, 3, 1, "ESCALATED"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newG2PWorld(t)
			w.tg.bench(t, http.MethodPut, "/control/v1/fault-plan", createFaultPlan(t, c.afterCommit))
			grant, err := w.trust.issueCreate(g2pCtx(t))
			if err != nil {
				t.Fatal(err)
			}

			res := w.run(t, grant)

			if r := res.Create; r.State != "OUTCOME_UNKNOWN" || r.TransportClass != "SERVER_5XX" || r.Attempt != 1 || r.Void != "" || r.Replayed {
				t.Fatalf("create run %+v; want one attempt whose 5xx is OUTCOME_UNKNOWN (INV-07)", r)
			}
			if res.Status != c.status || res.Reason != c.reason || res.Verdicts["create_escalation_case"] != c.verdict {
				t.Fatalf("result %s/%s, verdicts %v; want %s/%s with the create %s", res.Status, res.Reason, res.Verdicts, c.status, c.reason, c.verdict)
			}
			if err := w.arrivals.SweepDue(g2pCtx(t), g2pTenant, 10); err != nil {
				t.Fatal(err)
			}
			for q, want := range map[string]int{
				`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'DISPATCH_ATTEMPTED'`:  c.dispatches,
				`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_SPENT'`:         c.dispatches,
				`SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'RECEIPT'`:             c.dispatches,
				`SELECT count(*) FROM grant_spend WHERE tenant_id = $1`:                                         c.dispatches,
				`SELECT count(*) FROM decision_grant WHERE tenant_id = $1`:                                      c.dispatches,
				`SELECT count(*) FROM investigation WHERE tenant_id = $1 AND state = '` + c.investigation + `'`: 1,
			} {
				if got := w.count(t, q, g2pTenant); got != want {
					t.Errorf("%s = %d, want %d (%v)", q, got, want, w.events(t))
				}
			}
			creates := 0
			for _, cmd := range w.tg.commands(t) {
				if cmd.Operation != "create_case" {
					continue
				}
				creates++
				if cmd.Committed != c.afterCommit || cmd.FaultEffect == nil || *cmd.FaultEffect != "HTTP_5XX" {
					t.Errorf("create command %+v; want the faulted 503, committed %v", cmd, c.afterCommit)
				}
			}
			if truth := w.tg.state(t); creates != 1 || len(truth.Cases) != c.cases {
				t.Errorf("the target received %d creates and holds %d cases; want 1 and %d", creates, len(truth.Cases), c.cases)
			}
			if _, err := chain.Verify(g2pCtx(t), w.admin, g2pTenant); err != nil {
				t.Fatalf("the Record does not verify: %v", err)
			}
		})
	}
}
