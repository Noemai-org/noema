package modegate_test

// TRU-21 (REQ-TRU-017; SoT v1.18 §39 "ASSISTED", "Three confirmations, kept separate"): the named approver's approval and the requester's own confirmation of intent are different paths, and in ASSISTED only the
// first lets a grant be issued. SYNTHETIC values. The real SQL reads real confirmation rows.

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modegate"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

type fakeConfs map[string]modes.Path

func (f fakeConfs) Path(_ context.Context, _ pgx.Tx, _, event string) (modes.Path, error) {
	return f[event], nil
}

func (w *world) assistedGate(c fakeConfs) *modegate.TrustGate {
	g, err := modegate.NewTrustGateWith(trustCaps{w.caps}, c, w.clk)
	if err != nil {
		w.t.Fatal(err)
	}
	return g
}

func (w *world) authorizeWith(g *modegate.TrustGate, tenant, event string) (modes.Binding, error) {
	w.t.Helper()
	tx, err := w.trust[tenant].Begin(ctx(w.t))
	if err != nil {
		w.t.Fatal(err)
	}
	defer tx.Rollback(ctx(w.t)) //nolint:errcheck // a read
	return g.Authorize(ctx(w.t), tx, recorder.ModeStep{TenantID: tenant, CapabilityID: capID, ConfirmationEventID: event})
}

// SoT §39 ASSISTED: every action is approved by the named approver before the grant. No confirmation, the requester's own confirmation (SELF) and an event that does not exist are not that.
func TestAssistedIssuesOnlyAfterTheNamedApprover(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteAssisted)
	g := w.assistedGate(fakeConfs{"cfe_SELF": {Confirmed: true}, "cfe_ROLE": {Confirmed: true, NamedApprover: true}})
	for _, ev := range []string{"", "cfe_SELF", "cfe_NONE"} {
		if _, err := w.authorizeWith(g, tenantA, ev); modes.CodeOf(err) != modes.CodeApprovalRequired {
			t.Errorf("event %q: %v", ev, err)
		}
	}
	b, err := w.authorizeWith(g, tenantA, "cfe_ROLE")
	if err != nil || b.Effective != modes.Assisted || b.ConfigVersion != 1 {
		t.Errorf("%+v %v", b, err)
	}
}

// SoT §39 GOVERNED: no per-action approval; a tier B connector caps the same setting at ASSISTED, and then the approver is needed.
func TestGovernedCappedByTheTierNeedsTheApprover(t *testing.T) {
	w := newWorld(t)
	w.set(tenantA, 0, true, modes.WriteGoverned)
	g := w.assistedGate(fakeConfs{"cfe_ROLE": {Confirmed: true, NamedApprover: true}})
	if b, err := w.authorizeWith(g, tenantA, ""); err != nil || b.Effective != modes.Governed {
		t.Fatalf("uncapped: %+v %v", b, err)
	}
	w.caps.c.Tier = modes.Assisted
	if _, err := w.authorizeWith(g, tenantA, ""); modes.CodeOf(err) != modes.CodeApprovalRequired {
		t.Fatalf("capped at ASSISTED with no approver: %v", err)
	}
	if b, err := w.authorizeWith(g, tenantA, "cfe_ROLE"); err != nil || b.Effective != modes.Assisted {
		t.Fatalf("capped at ASSISTED with the approver: %+v %v", b, err)
	}
	w.caps.c.Tier = modes.Shadow
	if _, err := w.authorizeWith(g, tenantA, "cfe_ROLE"); modes.CodeOf(err) != modes.CodeModeInsufficient {
		t.Fatalf("capped at SHADOW: %v", err)
	}
}

// The real SQL, over real rows: an ACCEPT of a ROLE or MAKER_CHECKER request is the named approver's; an ACCEPT of a SELF request is the requester's own confirmation; a DECLINE, an event of another tenant
// and no event are no confirmation at all.
func TestTheSQLReadsHowAStepWasConfirmed(t *testing.T) {
	w := newWorld(t)
	insert := func(tenant, request, event, requirement, response string) {
		t.Helper()
		bi := confirm.BindingInput{PrincipalID: "prn_1", IntentHash: "sha256:i1", CapabilityID: "cap.change", TargetRef: "tgt_" + request, ParamsHash: "sha256:p1", EvidenceSetHash: "sha256:e1", PlanHash: "sha256:l1", PolicyVersion: "pol_v1"}
		hash, err := confirm.BindingHash(bi)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.trust[tenant].Exec(ctx(t), `INSERT INTO confirmation_request (tenant_id, confirmation_request_id, correlation_id, intent_id, intent_version, principal_id, intent_hash, capability_id, target_ref,
			params_hash, evidence_set_hash, plan_hash, policy_version, binding_hash, requirement, requester_id, expires_at)
			VALUES ($1, $2, 'cor_1', 'int_1', 1, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 'prn_1', now() + interval '1 hour')`,
			tenant, request, bi.PrincipalID, bi.IntentHash, bi.CapabilityID, bi.TargetRef, bi.ParamsHash, bi.EvidenceSetHash, bi.PlanHash, bi.PolicyVersion, hash, requirement); err != nil {
			t.Fatalf("request: %v", err)
		}
		if err := testpg.StorePacket(ctx(t), w.admin, w.trust[tenant], tenant, request); err != nil {
			t.Fatalf("packet: %v", err)
		}
		if _, err := w.trust[tenant].Exec(ctx(t), `INSERT INTO confirmation_answer (tenant_id, confirmation_event_id, confirmation_request_id, response, approver_id, approver_roles)
			VALUES ($1, $2, $3, $4, 'prn_2', ARRAY['reviewer'])`, tenant, event, request, response); err != nil {
			t.Fatalf("answer: %v", err)
		}
	}
	insert(tenantA, "cfr_R1", "cfe_R1", "ROLE:reviewer", "ACCEPT")
	insert(tenantA, "cfr_M1", "cfe_M1", "MAKER_CHECKER", "ACCEPT")
	insert(tenantA, "cfr_S1", "cfe_S1", "SELF", "ACCEPT")
	insert(tenantA, "cfr_D1", "cfe_D1", "ROLE:reviewer", "DECLINE")
	insert(tenantB, "cfr_B1", "cfe_B1", "ROLE:reviewer", "ACCEPT")
	want := map[string]modes.Path{"cfe_R1": {Confirmed: true, NamedApprover: true}, "cfe_M1": {Confirmed: true, NamedApprover: true}, "cfe_S1": {Confirmed: true}, "cfe_D1": {}, "cfe_B1": {}, "cfe_X": {}, "": {}}
	for ev, p := range want {
		tx, err := w.trust[tenantA].Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		got, err := modegate.SQLConfirmations{}.Path(ctx(t), tx, tenantA, ev)
		_ = tx.Rollback(ctx(t))
		if err != nil || got != p {
			t.Errorf("event %q: %+v %v, want %+v", ev, got, err, p)
		}
	}
	// and the whole path: ASSISTED issues for the ROLE answer, not for the SELF one, not for the DECLINE, not for the other tenant's
	w.set(tenantA, 0, true, modes.WriteAssisted)
	for ev, ok := range map[string]bool{"cfe_R1": true, "cfe_M1": true, "cfe_S1": false, "cfe_D1": false, "cfe_B1": false} {
		_, err := w.authorizeWith(mustGate(t, w), tenantA, ev)
		if (err == nil) != ok {
			t.Errorf("event %s: issued=%v err=%v", ev, err == nil, err)
		}
	}
}

func mustGate(t *testing.T, w *world) *modegate.TrustGate {
	t.Helper()
	g, err := modegate.NewTrustGate(trustCaps{w.caps}, w.clk)
	if err != nil {
		t.Fatal(err)
	}
	return g
}
