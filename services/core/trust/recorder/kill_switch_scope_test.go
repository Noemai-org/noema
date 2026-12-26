package recorder_test

// EXE-12, Trust side (REQ-EXE-008, REQ-OPS-002; INV-03, INV-12; A835, A866; SYNTHETIC): while a scope that covers a step of a decision is engaged (its capability, or its principal), the Writer
// issues no grant and writes nothing, as it does for the tenant's kill switch (EXE-06). A scope of another capability or principal, a cleared scope and another tenant's scope change nothing.
// A decision with no step still records. Real PostgreSQL, real tenant logins.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

const stepPrincipal = "usr_88213" // the principal step() names

func (w *world) setScope(t *testing.T, tenantID, kind, key string, engaged bool) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'X') ON CONFLICT (tenant_id) DO NOTHING`, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO kill_switch_scope (tenant_id, scope_kind, scope_key, engaged, changed_by) VALUES ($1, $2, $3, $4, 'synthetic')
		ON CONFLICT (tenant_id, scope_kind, scope_key) DO UPDATE SET engaged = EXCLUDED.engaged`, tenantID, kind, key, engaged); err != nil {
		t.Fatal(err)
	}
}

func TestAnEngagedScopeThatCoversAStepIssuesNoGrantAndWritesNothing(t *testing.T) { // INV-03, REQ-EXE-008
	for name, sc := range map[string][2]string{"capability": {"CAPABILITY", capability}, "principal": {"PRINCIPAL", stepPrincipal}} {
		w := newWorld(t)
		w.setScope(t, tenant, sc[0], sc[1], true)
		b := evaluated(t)
		res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
		if !errors.Is(err, recorder.ErrWritesDisabled) {
			t.Fatalf("%s: err %v, want ErrWritesDisabled", name, err)
		}
		if len(res.Grants) != 0 {
			t.Errorf("%s: %d grants returned", name, len(res.Grants))
		}
		if n := w.grantIssuedEvents(t, tenant); n != 0 {
			t.Fatalf("%s: %d GRANT_ISSUED events, want 0", name, n)
		}
		w.nothingRemains(t, "an engaged scope covers the step")
	}
}

func TestOneCoveredStepRefusesTheWholeDecision(t *testing.T) { // the plan is bound as a whole: no step of it is issued
	w := newWorld(t)
	w.setScope(t, tenant, "PRINCIPAL", "usr_second", true)
	b := evaluated(t)
	second := step(t)
	second.PlanStep = 2
	second.PrincipalID = "usr_second"
	_, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t), second), true)
	if !errors.Is(err, recorder.ErrWritesDisabled) {
		t.Fatalf("err %v, want ErrWritesDisabled", err)
	}
	if n := w.grantIssuedEvents(t, tenant); n != 0 {
		t.Fatalf("%d GRANT_ISSUED events, want 0", n)
	}
	w.nothingRemains(t, "one step is covered")
}

func TestAScopeThatDoesNotCoverTheStepOrIsClearedOrIsAnotherTenantsChangesNothing(t *testing.T) { // A866, INV-12
	cases := map[string]func(w *world){
		"another capability":   func(w *world) { w.setScope(t, tenant, "CAPABILITY", "sim.cap.other_thing", true) },
		"another principal":    func(w *world) { w.setScope(t, tenant, "PRINCIPAL", "usr_other", true) },
		"a cleared capability": func(w *world) { w.setScope(t, tenant, "CAPABILITY", capability, false) },
		"a cleared principal":  func(w *world) { w.setScope(t, tenant, "PRINCIPAL", stepPrincipal, false) },
		"another tenant's":     func(w *world) { w.setScope(t, otherTenant, "CAPABILITY", capability, true) },
	}
	for name, set := range cases {
		w := newWorld(t)
		set(w)
		b := evaluated(t)
		res, err := w.write(t, request(t, decision(t, decide.Allow, b), b, step(t)), true)
		if err != nil || len(res.Grants) != 1 {
			t.Fatalf("%s: %d grants, err %v; want one grant", name, len(res.Grants), err)
		}
	}
}

func TestADecisionWithNoStepStillRecordsWhileAScopeIsEngaged(t *testing.T) { // a read, an explanation or a refusal has no grant
	w := newWorld(t)
	w.setScope(t, tenant, "CAPABILITY", capability, true)
	w.setScope(t, tenant, "PRINCIPAL", stepPrincipal, true)
	b := evaluated(t)
	if _, err := w.write(t, request(t, decision(t, decide.Reject, b), b), true); err != nil {
		t.Fatalf("err %v, want the refusal to be recorded", err)
	}
	if n := w.count(t, recordsQ); n != 1 {
		t.Fatalf("%d refusals recorded, want 1", n)
	}
}

func TestTheScopeIsReadInTheCallersTransactionAtWriteTime(t *testing.T) { // the read is not cached: an engage between two writes is seen by the second
	w := newWorld(t)
	b := evaluated(t)
	r := request(t, decision(t, decide.Allow, b), b, step(t)) // its disposition is bound to this intent and hash, so the second write is the same request, not another intent (A317 to A328)
	if _, err := w.write(t, r, true); err != nil {
		t.Fatal(err)
	}
	w.setScope(t, tenant, "CAPABILITY", capability, true)
	// The engage between the two writes is seen by the second, even though its decision is already stored: the scope is read before the stored decision is looked up, as the tenant switch is.
	if _, err := w.write(t, r, true); !errors.Is(err, recorder.ErrWritesDisabled) {
		t.Fatalf("second write: err %v, want ErrWritesDisabled", err)
	}
}
