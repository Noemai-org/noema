package trustport

// A917, A1009 (REQ-STM-001): the plan inputs the intake hands over reach the Writer's request as a copy, and a decision with none sends none. Every value is SYNTHETIC.

import (
	"strings"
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
	r := recRequest(t, 1)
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
	if _, err := w.a.Record(recCtx(t), recRequest(t, 1)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM decision_plan_inputs`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d rows, %v; want none", n, err)
	}
}

// A1397 as restated by A1403 (INV-02, REQ-STM-001, AGENT-13): a fact the reconciler read as sealed evidence, such as a contact value the requester asked to set, reaches the decision's plan inputs, because the plan
// is recomputed from them at dispatch, and it reaches no other table of the database: no Record event, no outbox row, no confirmation, no packet. The scan reads every table of the schema as text, so
// a column or a table added later is covered too. Every value is SYNTHETIC. (Needs the database.)
func TestASealedFactIsInThePlanInputsRowAndInNoOtherTable(t *testing.T) {
	const sealed = "+0000000071-SYNTHETIC-SEALED-CONTACT"
	w := newRecWorld(t)
	r := recRequest(t, 1)
	r.PlanInputs = &intake.RecordPlanInputs{Capabilities: []string{"x.cap.one"}, PolicyParams: map[string]map[string]string{"x.cap.one": {"p": "v"}}, Facts: map[string]string{"contact_value": sealed}, SLAPhase: "AT_RISK"}
	if _, err := w.a.Record(recCtx(t), r); err != nil {
		t.Fatal(err)
	}
	rows, err := w.admin.Query(recCtx(t), `SELECT table_name FROM information_schema.tables WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(tables) == 0 {
		t.Fatalf("tables: %d, %v", len(tables), err)
	}
	var holding []string
	for _, name := range tables {
		var n int
		if err := w.admin.QueryRow(recCtx(t), `SELECT count(*) FROM public.`+pgIdent(name)+` AS x WHERE row_to_json(x)::text LIKE '%' || $1 || '%'`, sealed).Scan(&n); err != nil {
			t.Fatalf("scan %s: %v", name, err)
		}
		if n > 0 {
			holding = append(holding, name)
		}
	}
	if len(holding) != 1 || holding[0] != "decision_plan_inputs" {
		t.Errorf("the sealed value is in %v; it belongs in decision_plan_inputs alone", holding)
	}
}

// pgIdent quotes a table name read from the catalogue.
func pgIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}
