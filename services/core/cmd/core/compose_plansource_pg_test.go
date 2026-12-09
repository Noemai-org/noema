package main

// STM-01 (A917, A868; REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001; INV-03, INV-12, INV-17): the plan source's pinned inputs are read from the Record as the tenant's own Execution
// login, under forced row security, in one query over the decision, its stored plan inputs (migration 0058) and the admitted intent it names (migration 0026). No fake stands in for
// the database. All data is SYNTHETIC.

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/db"
)

type pinsWorld struct {
	admin     *pgxpool.Pool
	trust     map[string]*pgxpool.Pool
	execution map[string]*pgxpool.Pool
}

func (w *pinsWorld) reader() planInputsReader {
	pools := map[string]rowQuerier{}
	for tenant, p := range w.execution {
		pools[tenant] = p
	}
	return planInputsOver(pools)
}

func pinsCtx(t *testing.T) context.Context {
	t.Helper()
	c, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	return c
}

func newPinsWorld(t *testing.T) *pinsWorld {
	t.Helper()
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(pinsCtx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := &pinsWorld{admin: admin, trust: map[string]*pgxpool.Pool{}, execution: map[string]*pgxpool.Pool{}}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if _, err := admin.Exec(pinsCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank')`, tenant); err != nil {
			t.Fatal(err)
		}
		w.trust[tenant] = testpg.TenantLogin(t, admin, dsn, "trust_rw", tenant)
		w.execution[tenant] = testpg.TenantLogin(t, admin, dsn, "execution_rw", tenant)
	}
	return w
}

// decide records an ALLOW decision of the tenant that names the intent int_synth01 at the fixture hash and the pinned versions, as the administrator.
func (w *pinsWorld) decide(t *testing.T, tenant, decision, outcome string) {
	t.Helper()
	doc := testpg.DecisionDocJSON(decision, tenant, testpg.FixtureIntentHash, testpg.FixturePolicyVersion, "corr_synth01")
	if _, err := w.admin.Exec(pinsCtx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, ($3::jsonb || '{"pack_version": "pack_1@1"}'::jsonb) || jsonb_build_object('outcome', $4::text), $4, $5, '[]', 'k1', 'aa')`, decision, tenant, doc, outcome, testpg.FixtureIntentHash); err != nil {
		t.Fatal(err)
	}
}

// admit stores the intent int_synth01 at a version, with the fixture hash.
func (w *pinsWorld) admit(t *testing.T, tenant string, version int) {
	t.Helper()
	supersedes := "NULL"
	if version > 1 {
		supersedes = fmt.Sprintf("'int_synth01@%d'", version-1)
	}
	corr := "corr_synth01" // one chain of one investigation: every version carries the same correlation
	doc := fmt.Sprintf(`jsonb_build_object('intent_id', 'int_synth01', 'tenant_id', '%s', 'correlation_id', '%s', 'version', %d, 'supersedes', %s::text, 'status', 'VALIDATED', 'intent_node', 'fin.refund')`, tenant, corr, version, supersedes)
	if _, err := w.admin.Exec(pinsCtx(t), fmt.Sprintf(`INSERT INTO admitted_intent (tenant_id, intent_id, version, supersedes, intent_node, intent_hash, correlation_id, json, logical_resolution_epoch, subject_ref)
		VALUES ('%s', 'int_synth01', %d, %s, 'fin.refund', '%s', '%s', %s, 2, 'fin.transaction:txn_synth1')`, tenant, version, supersedes, testpg.FixtureIntentHash, corr, doc)); err != nil {
		t.Fatal(err)
	}
}

// store writes the decision's plan inputs as Trust's login, in the way the decision's transaction does.
func (w *pinsWorld) store(t *testing.T, tenant, decision, caps, params, facts string) {
	t.Helper()
	if _, err := w.trust[tenant].Exec(pinsCtx(t), `INSERT INTO decision_plan_inputs (tenant_id, decision_id, capabilities, policy_params, facts, sla_phase) VALUES ($1, $2, $3::jsonb, $4::jsonb, $5::jsonb, 'RUNNING')`,
		tenant, decision, caps, params, facts); err != nil {
		t.Fatal(err)
	}
}

// A917, A868: the tenant's Execution login reads the pins of its own decision, and the stored plan inputs with them.
func TestThePinsAreReadForTheDecisionAsTheTenantsOwnExecutionLogin(t *testing.T) {
	w := newPinsWorld(t)
	w.admit(t, "ten_aa", 1)
	w.decide(t, "ten_aa", "dec_aa1", "ALLOW")
	w.store(t, "ten_aa", "dec_aa1", `["fin.refund_correction"]`, `{"fin.refund_correction": {"limit_class": "standard"}}`, `{"case_id": "case_1"}`)
	got, err := w.reader().Inputs(pinsCtx(t), "ten_aa", "dec_aa1")
	if err != nil {
		t.Fatal(err)
	}
	want := planInputs{Outcome: "ALLOW", PolicyVersion: testpg.FixturePolicyVersion, PackVersion: "pack_1@1", CorrelationID: "corr_synth01", IntentID: "int_synth01", IntentVersion: 1,
		IntentHash: testpg.FixtureIntentHash, IntentNode: "fin.refund", SubjectRef: "fin.transaction:txn_synth1", Epoch: 2, Capabilities: []string{"fin.refund_correction"},
		PolicyParams: map[string]map[string]string{"fin.refund_correction": {"limit_class": "standard"}}, Facts: map[string]string{"case_id": "case_1"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("inputs %+v, want %+v", got, want)
	}
}

// INV-12: a tenant's login reads no other tenant's decision, and a tenant with no login is no read.
func TestAnotherTenantsDecisionAndATenantWithNoLoginAreNotRead(t *testing.T) {
	w := newPinsWorld(t)
	w.admit(t, "ten_aa", 1)
	w.decide(t, "ten_aa", "dec_aa1", "ALLOW")
	w.store(t, "ten_aa", "dec_aa1", `["fin.refund_correction"]`, `{}`, `{}`)
	if _, err := w.reader().Inputs(pinsCtx(t), "ten_bb", "dec_aa1"); err == nil {
		t.Error("tenant bb's login read tenant aa's decision")
	}
	if _, err := w.reader().Inputs(pinsCtx(t), "ten_cc", "dec_aa1"); err == nil {
		t.Error("a tenant with no login was read")
	}
	if _, err := w.reader().Inputs(pinsCtx(t), "ten_aa", "dec_none"); err == nil {
		t.Error("a decision that does not exist was read")
	}
}

// A917: a decision with no stored plan inputs, and one that names no admitted intent, give pins with the member empty, which the plan source refuses by name; they are never filled in.
func TestAMissingStoredInputOrAdmittedIntentIsAnEmptyMemberNotAGuess(t *testing.T) {
	w := newPinsWorld(t)
	w.decide(t, "ten_aa", "dec_aa1", "ALLOW")
	got, err := w.reader().Inputs(pinsCtx(t), "ten_aa", "dec_aa1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Capabilities) != 0 || got.IntentID != "" || got.IntentVersion != 0 || got.IntentNode != "" || got.Outcome != "ALLOW" {
		t.Fatalf("inputs %+v: want the decision's own pins and nothing from a missing intent or stored row", got)
	}
}

// A917: a decision whose intent hash names two admitted versions has no one version to plan from; it is an error.
func TestADecisionWhoseIntentHashNamesTwoVersionsIsNotRead(t *testing.T) {
	w := newPinsWorld(t)
	w.admit(t, "ten_aa", 1)
	w.admit(t, "ten_aa", 2)
	w.decide(t, "ten_aa", "dec_aa1", "ALLOW")
	w.store(t, "ten_aa", "dec_aa1", `["fin.refund_correction"]`, `{}`, `{}`)
	if _, err := w.reader().Inputs(pinsCtx(t), "ten_aa", "dec_aa1"); err == nil {
		t.Fatal("two versions with the decision's hash were read as one")
	}
}

// AGENT-16: a context with no deadline is not read.
func TestPinsAreNotReadWithoutADeadline(t *testing.T) {
	w := newPinsWorld(t)
	if _, err := w.reader().Inputs(context.Background(), "ten_aa", "dec_aa1"); err == nil {
		t.Fatal("a context with no deadline was read")
	}
}
