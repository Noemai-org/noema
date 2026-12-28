package main

// RES-04 (REQ-RES-004; US-13; INV-03, INV-17, INV-19, INV-20): a compensation that lands between the grant and the dispatch stops the write. The stack is real (res04_world_test.go).

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

// issue signs and records a grant as Trust would, bound to the pack and to the target's version its evidence was sealed at.
func (w *r4World) issue(t *testing.T, capability, action string, params map[string]any, conditional bool) string {
	t.Helper()
	ctx, s := g2pCtx(t), w.trust
	hash, err := crypto.HashOf(params)
	if err != nil {
		t.Fatal(err)
	}
	s.n++
	now := s.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_comp%04d", s.n), DecisionID: g2pDecision, PrincipalID: r4Principal, IntentHash: g2pHash(1), CapabilityID: capability,
		TargetRef: g2pSubject(), ParamsHash: hash, EvidenceSetHash: g2pHash(2), PlanHash: g2pHash(3), PlanStep: int64(s.n), PolicyVersion: g2pPolicy + "@1.0", PackVersion: w.pack.Ref(),
		TargetVersions: []controller.TargetVersion{{ResourceRef: g2pSubject(), Source: firstPackID(r4Load(t).Primary), VersionToken: r4TokenAtSeal}},
		NotBefore:      now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339), Nonce: fmt.Sprintf("n_comp%04d", s.n), SingleUse: true, TenantID: g2pTenant, CorrelationID: g2pCorr}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := s.keys.SignWith(g2pKeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		t.Fatal(err)
	}
	if err := testpg.AdmitIntent(ctx, s.admin, g2pTenant, g.CorrelationID, g.IntentHash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', $4, '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`,
		g.DecisionID, g2pTenant, testpg.DecisionDocJSON(g.DecisionID, g2pTenant, g.IntentHash, g.PolicyVersion, g.CorrelationID), g.IntentHash); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, g2pTenant, g.DecisionID, g.Nonce, string(canon), g2pPolicy, g.ExpiresAt, g2pKeyID, sig); err != nil {
		t.Fatal(err)
	}
	if err := bindGrantToMode(ctx, s.pool, g2pTenant, g.GrantID, capability); err != nil {
		t.Fatal(err)
	}
	s.plans[g.GrantID] = controller.PlanStep{PlanHash: g.PlanHash, Step: g.PlanStep, CapabilityID: capability, Registered: true, AdapterExists: true, Params: params, TimeoutMS: g2pDispatchMS, Conditional: conditional,
		KeyFields: controller.KeyFields{SubjectRef: g2pKeySubject, LogicalAction: action, ReasonCode: packReasons[0], PolicyScope: g2pPolicy, LogicalResolutionEpoch: "1"}}
	return g.GrantID
}

func (w *r4World) execute(t *testing.T, grantID string) controller.Outcome {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	out, err := w.ctl.Execute(ctx, g2pTenant, grantID)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	return out
}

// opening is a grant for the write that opens what the later writes act on; the shipped pack lists it.
func (w *r4World) opening(t *testing.T) string {
	t.Helper()
	return w.issue(t, r4Capability(t, "CREATE_WORK_ITEM"), "ESCALATE_CASE", map[string]any{"transaction_ref": g2pSubject(), "reason_code": packReasons[0], "created_by_intent": g2pIntent, "epoch": int64(1)}, false)
}

// openTarget sends the opening write while the target is as it was at the seal.
func (w *r4World) openTarget(t *testing.T) {
	t.Helper()
	out := w.execute(t, w.opening(t))
	if out.Void != "" || out.Receipt == nil {
		t.Fatalf("the opening write was not sent: %+v", out)
	}
	held := w.tg.state(t).Cases
	if len(held) != 1 {
		t.Fatalf("the target system holds %d; want 1", len(held))
	}
	w.opened = held[0].CaseID
}

// reference is a grant to log a reference: a write the shipped pack does not list.
func (w *r4World) reference(t *testing.T) string {
	t.Helper()
	return w.issue(t, r4Capability(t, "LOG_REFERENCE"), "LOG_REFERENCE", map[string]any{"case_id": w.opened}, true)
}

// evidence is a grant to add evidence: a write the shipped pack lists.
func (w *r4World) evidence(t *testing.T) string {
	t.Helper()
	return w.issue(t, r4Capability(t, "APPEND_EVIDENCE"), "RECORD_EVIDENCE", map[string]any{"case_id": w.opened, "payload": g2pPayload}, false)
}

func (w *r4World) commands(t *testing.T, operation string) int {
	t.Helper()
	n := 0
	for _, c := range w.tg.commands(t) {
		if c.Operation == operation {
			n++
		}
	}
	return n
}

func (w *r4World) count(t *testing.T, q string, args ...any) int {
	t.Helper()
	var n int
	if err := w.admin.QueryRow(g2pCtx(t), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// mustBeVoid checks a write that was stopped at E7: the reason, one GRANT_VOIDED on the Record, nothing spent for it and no command at the target.
func (w *r4World) mustBeVoid(t *testing.T, grantID string, out controller.Outcome, want controller.VoidReason, changedFact string) {
	t.Helper()
	if n := w.commands(t, "create_complaint") + w.commands(t, "append_evidence"); n != 0 {
		t.Fatalf("the target received %d commands; want none: the write was dispatched (outcome %+v)", n, out)
	}
	if out.Void != want || out.Receipt != nil {
		t.Fatalf("outcome %+v; want the grant void as %s", out, want)
	}
	if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'GRANT_VOIDED' AND object_ref = $2 AND payload->>'reason' = $3`, g2pTenant, grantID, string(want)); n != 1 {
		t.Errorf("%d GRANT_VOIDED events with %s; want 1", n, want)
	}
	if n := w.count(t, `SELECT count(*) FROM grant_spend WHERE tenant_id = $1 AND grant_id = $2`, g2pTenant, grantID); n != 0 {
		t.Errorf("the grant was spent")
	}
	if changedFact == "" {
		return
	}
	failed := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'REVALIDATION_FAILED' AND payload->>'changed_fact' = $2`, g2pTenant, changedFact)
	if failed != 1 {
		t.Errorf("%d REVALIDATION_FAILED events that name %s; want 1", failed, changedFact)
	}
}

// stoppedByCompensation presents the grant: it is void as a changed state, the Record holds that once, nothing is spent for it and the target got no follow-up command.
func (w *r4World) stoppedByCompensation(t *testing.T, grantID string) {
	t.Helper()
	const observed = `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'REVALIDATION_FAILED' AND payload->>'changed_fact' = $2`
	before := w.count(t, observed, g2pTenant, controller.FactCompensation)
	w.mustBeVoid(t, grantID, w.execute(t, grantID), controller.VoidStateChanged, "")
	if n := w.count(t, observed, g2pTenant, controller.FactCompensation) - before; n != 1 {
		t.Errorf("%d REVALIDATION_FAILED events that name the compensation; want 1", n)
	}
}

// revalidationReads is how many evidence items this tenant's Record holds that were read for a revalidation.
func (w *r4World) revalidationReads(t *testing.T) int {
	t.Helper()
	return w.count(t, `SELECT count(*) FROM evidence_item WHERE tenant_id = $1 AND read_by = 'EXECUTION_REVALIDATION'`, g2pTenant)
}

// US-13, REQ-RES-004: the compensation posts after the grant was issued and before the write is dispatched. The write is stopped, the Record says why, and the target receives no command.
func TestACompensationThatLandsAfterTheGrantVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	w.openTarget(t)
	grant, before := w.reference(t), w.revalidationReads(t)

	w.src.compensate(t, "POSTED")

	w.mustBeVoid(t, grant, w.execute(t, grant), controller.VoidStateChanged, controller.FactCompensation)
	if n := w.revalidationReads(t) - before; n != 4 {
		t.Errorf("%d evidence items read for the revalidation; want the target's four, read fresh", n)
	}
	if n := w.count(t, `SELECT count(*) FROM context_snapshot WHERE tenant_id = $1`, g2pTenant); n != 0 {
		t.Errorf("%d snapshots; the revalidation seals none", n)
	}
	// A second presentation of the void grant still sends nothing (AGENT-08).
	if out := w.execute(t, grant); out.Receipt != nil || w.commands(t, "create_complaint") != 0 {
		t.Errorf("the void grant was dispatched when presented again: %+v", out)
	}
}

// REQ-RES-004: with no compensation the same write is dispatched, once.
func TestWithNoCompensationTheWriteIsDispatched(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	w.openTarget(t)
	before := w.revalidationReads(t)
	out := w.execute(t, w.reference(t))
	if out.Void != "" || out.Receipt == nil || w.commands(t, "create_complaint") != 1 {
		t.Fatalf("outcome %+v; want one dispatched write", out)
	}
	if n := w.revalidationReads(t) - before; n != 4 {
		t.Errorf("%d evidence items read for the revalidation; want 4", n)
	}
}

// INV-19: a source that cannot answer is never "no compensation". The grant is void and nothing is sent.
func TestAReadThatCannotBeMadeVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	w.openTarget(t)
	grant := w.reference(t)
	w.src.unavailable(t)
	w.mustBeVoid(t, grant, w.execute(t, grant), controller.VoidRevalidationFailed, "")
}

// INV-19: a compensation that is still pending can go either way, so the state is not known and the grant is void.
func TestACompensationStillPendingVoidsTheWrite(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true)
	w.openTarget(t)
	grant := w.reference(t)
	w.src.compensate(t, "PENDING")
	w.mustBeVoid(t, grant, w.execute(t, grant), controller.VoidRevalidationFailed, "")
}

// A2313 (OD-P-327, REQ-RES-004): a compensation that is not the whole amount in one entry is not observed as one, and the write is stopped all the same: the grant is void and nothing is sent.
func TestACompensationThatIsNotTheWholeAmountIsNotConfirmedAndStillStopsTheWrite(t *testing.T) {
	t.Parallel()
	for name, parts := range map[string]func(whole int64) []int64{
		"smaller":    func(whole int64) []int64 { return []int64{whole - 1} },
		"larger":     func(whole int64) []int64 { return []int64{whole + 1} },
		"two halves": func(whole int64) []int64 { return []int64{whole / 2, whole / 2} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := newR4World(t, true)
			w.openTarget(t)
			grant := w.reference(t)
			w.src.compensateInParts(t, parts)
			out := w.execute(t, grant)
			if out.Void == "" || out.Receipt != nil || w.commands(t, "create_complaint") != 0 {
				t.Fatalf("outcome %+v; want a void grant and no command", out)
			}
			if n := w.count(t, `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'REVALIDATION_FAILED' AND payload->>'changed_fact' = $2`, g2pTenant, controller.FactCompensation); n != 0 {
				t.Errorf("the Record says the compensation was observed (%d)", n)
			}
		})
	}
}

// A1965: after a confirmed compensation no further write is made, a write the pack lists for a frozen target included.
func TestAListedWriteIsStoppedByTheCompensationToo(t *testing.T) {
	t.Parallel()
	w := newR4World(t, true, r4Capability(t, "LOG_REFERENCE"))
	w.openTarget(t)
	evidence, reference := w.evidence(t), w.reference(t)
	w.src.compensate(t, "POSTED")
	w.stoppedByCompensation(t, evidence)
	w.stoppedByCompensation(t, reference)
}

// INV-17, INV-19: the pack that ships reads no compensation, so its reconciliation cannot show one. The target's version still moved after the seal, so the write is stopped as a changed state.
func TestWithTheShippedMappingACompensationStillStopsTheWriteAsAChangedTarget(t *testing.T) {
	t.Parallel()
	w := newR4World(t, false)
	w.openTarget(t)
	grant := w.reference(t)
	w.src.compensate(t, "POSTED")
	w.mustBeVoid(t, grant, w.execute(t, grant), controller.VoidStateChanged, "target_version")
}
