package db_test

// STM-01, migration 0058 (A917; REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001; INV-03, INV-17, INV-18): the inputs the plan source recomputes the plan from are stored in the decision's own
// transaction, by Trust's login, and read by Execution's. One row per ALLOW decision of the tenant: the capabilities that could run at that evaluation, the policy params and the facts a
// continuation step planned with. A row is never changed, and no other login writes it. These tests connect as real tenant logins under forced row security. All data is SYNTHETIC.

import (
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

type dpiWorld struct {
	admin                                            *pgxpool.Pool
	trustA, trustB, executionA, executionB, outcomeA *pgxpool.Pool
}

func newDpiWorld(t *testing.T) *dpiWorld {
	t.Helper()
	pool, dsn := migratedDSN(t)
	for _, q := range []string{`INSERT INTO tenant (tenant_id, name) VALUES ('ten_a', 'A')`, `INSERT INTO tenant (tenant_id, name) VALUES ('ten_b', 'B')`} {
		if _, err := pool.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	for _, q := range []string{decisionRow("dec_allow", "ten_a", "ALLOW"), decisionRow("dec_second", "ten_a", "ALLOW"), decisionRow("dec_confirm", "ten_a", "CONFIRM"), decisionRow("dec_other", "ten_b", "ALLOW")} {
		if _, err := pool.Exec(ctx(t), q); err != nil {
			t.Fatal(err)
		}
	}
	return &dpiWorld{admin: pool,
		trustA: testpg.TenantLogin(t, pool, dsn, "trust_rw", "ten_a"), trustB: testpg.TenantLogin(t, pool, dsn, "trust_rw", "ten_b"),
		executionA: testpg.TenantLogin(t, pool, dsn, "execution_rw", "ten_a"), executionB: testpg.TenantLogin(t, pool, dsn, "execution_rw", "ten_b"),
		outcomeA: testpg.TenantLogin(t, pool, dsn, "outcome_rw", "ten_a")}
}

func dpiInsert(tenant, decision, caps, params, facts string) string {
	return fmt.Sprintf(`INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts) VALUES ('%s', '%s', '%s'::jsonb, '%s'::jsonb, '%s'::jsonb)`, tenant, decision, caps, params, facts)
}

const (
	dpiCaps   = `["fin.refund_correction"]`
	dpiParams = `{"fin.refund_correction": {"limit_class": "standard"}}`
	dpiFacts  = `{"case_id": "case_1"}`
)

// A917: Trust stores the inputs of its ALLOW decision; Execution reads them for its own tenant and for no other.
func TestTrustStoresThePlanInputsOfItsAllowDecisionAndExecutionReadsThem(t *testing.T) {
	w := newDpiWorld(t)
	if err := tryCommit(t, w.trustA, dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, dpiFacts)); err != nil {
		t.Fatalf("Trust stores the inputs of its ALLOW decision: %v", err)
	}
	var caps string
	if err := w.executionA.QueryRow(ctx(t), `SELECT capabilities::text FROM decision_plan_inputs WHERE decision_id = 'dec_allow'`).Scan(&caps); err != nil || caps != `["fin.refund_correction"]` {
		t.Fatalf("Execution reads %q, %v", caps, err)
	}
	if n := countRows(t, w.executionB, "decision_plan_inputs"); n != 0 {
		t.Fatalf("another tenant's Execution login sees %d rows", n)
	}
	if n := countRows(t, w.trustB, "decision_plan_inputs"); n != 0 {
		t.Fatalf("another tenant's Trust login sees %d rows", n)
	}
}

// A917, INV-03: only Trust writes the inputs, and only for its own tenant; Execution and Outcome write nothing.
func TestOnlyTrustWritesThePlanInputsAndOnlyForItsOwnTenant(t *testing.T) {
	w := newDpiWorld(t)
	stmt := dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, dpiFacts)
	wantCode(t, tryAs(t, w.executionA, stmt), denied, "Execution writes")
	wantCode(t, tryAs(t, w.outcomeA, stmt), denied, "Outcome writes")
	wantCode(t, tryAs(t, w.trustB, stmt), denied, "another tenant's Trust login writes")
	wantCode(t, tryAs(t, w.trustA, dpiInsert("ten_b", "dec_other", dpiCaps, dpiParams, dpiFacts)), denied, "Trust writes a row of another tenant")
	if n := countRows(t, w.admin, "decision_plan_inputs"); n != 0 {
		t.Fatalf("%d rows after the refusals", n)
	}
}

// A917, A868: the inputs belong to an ALLOW decision of the same tenant, once, and have the shape the planner takes; anything else is refused and nothing is stored.
func TestThePlanInputsMustBelongToOneAllowDecisionAndHaveTheShapeThePlannerTakes(t *testing.T) {
	w := newDpiWorld(t)
	refused := map[string]string{
		"a decision that is not an ALLOW":          dpiInsert("ten_a", "dec_confirm", dpiCaps, dpiParams, dpiFacts),
		"a decision that does not exist":           dpiInsert("ten_a", "dec_missing", dpiCaps, dpiParams, dpiFacts),
		"another tenant's decision":                dpiInsert("ten_a", "dec_other", dpiCaps, dpiParams, dpiFacts),
		"no capability":                            dpiInsert("ten_a", "dec_allow", `[]`, dpiParams, dpiFacts),
		"capabilities that are not a list":         dpiInsert("ten_a", "dec_allow", `{"a": 1}`, dpiParams, dpiFacts),
		"a capability that is not a string":        dpiInsert("ten_a", "dec_allow", `[1]`, dpiParams, dpiFacts),
		"a capability that is not a pack ID":       dpiInsert("ten_a", "dec_allow", `["Refund"]`, dpiParams, dpiFacts),
		"a capability twice":                       dpiInsert("ten_a", "dec_allow", `["fin.refund_correction", "fin.refund_correction"]`, dpiParams, dpiFacts),
		"policy params that are not an object":     dpiInsert("ten_a", "dec_allow", dpiCaps, `[]`, dpiFacts),
		"a policy param that is not a string":      dpiInsert("ten_a", "dec_allow", dpiCaps, `{"fin.refund_correction": {"limit_class": 1}}`, dpiFacts),
		"policy params of a capability not listed": dpiInsert("ten_a", "dec_allow", dpiCaps, `{"fin.other": {"limit_class": "standard"}}`, dpiFacts),
		"facts that are not an object":             dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, `[]`),
		"a fact that is not a string":              dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, `{"case_id": 1}`),
		"no policy params member (null)":           fmt.Sprintf(`INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts) VALUES ('ten_a', 'dec_allow', '%s'::jsonb, NULL, '{}'::jsonb)`, dpiCaps),
	}
	for name, stmt := range refused {
		if err := tryAs(t, w.trustA, stmt); err == nil {
			t.Errorf("%s: stored", name)
		} else {
			wantRefused(t, err)
		}
	}
	if err := tryCommit(t, w.trustA, dpiInsert("ten_a", "dec_allow", dpiCaps, `{}`, `{}`)); err != nil {
		t.Fatalf("a first evaluation with no policy params and no facts: %v", err)
	}
	wantCode(t, tryAs(t, w.trustA, dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, dpiFacts)), violation, "a second row for the same decision")
	if n := countRows(t, w.admin, "decision_plan_inputs"); n != 1 {
		t.Fatalf("%d rows, want the one stored", n)
	}
}

// A917, REQ-DATA-001: a stored row is never changed, deleted or truncated, by any login.
func TestAStoredPlanInputsRowIsNeverChanged(t *testing.T) {
	w := newDpiWorld(t)
	if err := tryCommit(t, w.trustA, dpiInsert("ten_a", "dec_allow", dpiCaps, dpiParams, dpiFacts)); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*pgxpool.Pool{w.trustA, w.admin} {
		for _, stmt := range []string{`UPDATE decision_plan_inputs SET capabilities = '["fin.x"]'::jsonb`, `DELETE FROM decision_plan_inputs`, `TRUNCATE decision_plan_inputs`} {
			if err := tryAs(t, p, stmt); err == nil {
				t.Errorf("%q succeeded", stmt)
			}
		}
	}
	for _, stmt := range []string{`UPDATE decision_plan_inputs SET capabilities = '["fin.x"]'::jsonb`, `DELETE FROM decision_plan_inputs`} {
		wantCode(t, tryAs(t, w.executionA, stmt), denied, "Execution changes a row")
	}
	if n := countRows(t, w.admin, "decision_plan_inputs"); n != 1 {
		t.Fatalf("%d rows", n)
	}
}

// tryCommit runs one statement as the pool's login and commits it.
func tryCommit(t *testing.T, p *pgxpool.Pool, stmt string) error {
	t.Helper()
	_, err := p.Exec(ctx(t), stmt)
	return err
}
