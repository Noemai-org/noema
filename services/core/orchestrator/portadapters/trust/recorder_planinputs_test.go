package trustport

// A917, A1009 (REQ-STM-001): the plan inputs the intake hands over reach the Writer's request as a copy, and a decision with none sends none. Every value is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestThePlanInputsReachTheWritersRequestAsACopy(t *testing.T) {
	in := &intake.RecordPlanInputs{Capabilities: []string{"x.cap.one"}, PolicyParams: map[string]map[string]string{"x.cap.one": {"p": "v"}}, Facts: map[string]string{"k": "v"}, SLAPhase: "RUNNING"}
	got := planInputsOf(in)
	if got == nil || got.SLAPhase != "RUNNING" || got.Capabilities[0] != "x.cap.one" || got.PolicyParams["x.cap.one"]["p"] != "v" || got.Facts["k"] != "v" {
		t.Fatalf("mapped %+v", got)
	}
	in.Capabilities[0], in.PolicyParams["x.cap.one"]["p"], in.Facts["k"] = "changed", "changed", "changed"
	if got.Capabilities[0] != "x.cap.one" || got.PolicyParams["x.cap.one"]["p"] != "v" || got.Facts["k"] != "v" {
		t.Errorf("the mapped inputs share memory with the intake's: %+v", got)
	}
	if planInputsOf(nil) != nil {
		t.Error("a decision with no plan inputs sends none")
	}
}

// A917, A1009: the inputs are stored in the decision's own transaction, so Execution's plan source can recompute the plan; without them the decision has no row. (Needs the database.)
func TestRecordStoresThePlanInputsWithTheDecision(t *testing.T) {
	w := newRecWorld(t)
	r := w.action(t, 1)
	r.PlanInputs = &intake.RecordPlanInputs{Capabilities: []string{"x.cap.one"}, PolicyParams: map[string]map[string]string{"x.cap.one": {"p": "v"}}, Facts: map[string]string{"k": "v"}, SLAPhase: "AT_RISK"}
	got, err := w.a.Record(recCtx(t), r)
	if err != nil {
		t.Fatal(err)
	}
	var caps, params, facts, phase string
	if err := w.admin.QueryRow(recCtx(t), `SELECT capabilities::text, policy_params::text, facts::text, sla_phase FROM decision_plan_inputs WHERE decision_id = $1`, got.DecisionID).Scan(&caps, &params, &facts, &phase); err != nil {
		t.Fatalf("no plan inputs row for the decision: %v", err)
	}
	if caps != `["x.cap.one"]` || params != `{"x.cap.one": {"p": "v"}}` || facts != `{"k": "v"}` || phase != "AT_RISK" {
		t.Errorf("stored %s %s %s %s", caps, params, facts, phase)
	}
}

func TestRecordWithNoPlanInputsStoresNoRow(t *testing.T) {
	w := newRecWorld(t)
	if _, err := w.a.Record(recCtx(t), w.action(t, 1)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM decision_plan_inputs`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows, %v; want none", n, err)
	}
}
