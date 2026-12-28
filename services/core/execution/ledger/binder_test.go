package ledger_test

// TRU-08 follow-up (DEBT-23, REQ-TRU-005, REQ-EXE-001, INV-09, INV-12): the database half of the production controller.Binder. As the tenant's Execution login it
// reads (1) the active policy version of the grant's policy_id from the publication store and (2) whether the grant's decision is still an ALLOW under that active
// version. It fails closed: an unknown decision, a missing publication, another version, another tenant's rows and an unwired source all answer "no". The intent
// hash and the stored plan come from sources other tasks build, so they are ports here. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
)

const (
	policy     = "pol_escalate"
	intentHash = "sha256:0000000000000000000000000000000000000000000000000000000000000001"
)

func (w *world) publish(t *testing.T, version string) {
	t.Helper()
	// Only the operations path publishes (SEC-04, A1963); the Execution login only reads.
	if err := testpg.PublishPolicy(t, w.admin, tenant, policy, version, "sha256:00000000000000000000000000000000000000000000000000000000000000aa"); err != nil {
		t.Fatal(err)
	}
}

func (w *world) storeBinder() *ledger.StoreBinder {
	return &ledger.StoreBinder{Pool: w.exec, Ledger: w.led}
}

func grantAt(w *world, t *testing.T, n int, version string) controller.Grant {
	t.Helper()
	// A grant carries the policy version of its decision record (migration 0012), so each version has its own recorded decision.
	return w.issue(t, n, func(g *controller.Grant) {
		g.PolicyVersion = policy + "@" + version
		g.DecisionID = "dec_v" + strings.ReplaceAll(version, ".", "")
	})
}

func TestTheActivePolicyVersionIsTheHighestPublishedOne(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	g := grantAt(w, t, 1, "1.0")
	if got, err := b.ActivePolicyVersion(ctx(t), g); err != nil || got != "" {
		t.Fatalf("no publication: %q, %v; want \"\" (fail closed)", got, err)
	}
	w.publish(t, "1.0")
	w.publish(t, "2.0")
	w.publish(t, "10.0") // numeric, not text, order
	if got, err := b.ActivePolicyVersion(ctx(t), g); err != nil || got != policy+"@10.0" {
		t.Fatalf("got %q, %v; want %s@10.0", got, err, policy)
	}
	if got, err := b.ActivePolicyVersion(ctx(t), controller.Grant{TenantID: tenant, PolicyVersion: "no-at-sign"}); err != nil || got != "" {
		t.Fatalf("a policy version with no @: %q, %v; want \"\"", got, err)
	}
}

func TestADecisionIsStillAllowedOnlyWhileItsPolicyVersionIsActive(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	w.publish(t, "1.0")
	g := grantAt(w, t, 1, "1.0")
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || !ok {
		t.Fatalf("the ALLOW decision under the active version: %v, %v; want allowed", ok, err)
	}
	w.publish(t, "2.0")
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || ok {
		t.Fatalf("after 2.0 was published: %v, %v; want not allowed (POLICY_SUPERSEDED)", ok, err)
	}
	g2 := grantAt(w, t, 2, "2.0")
	if ok, err := b.DecisionStillAllowed(ctx(t), g2); err != nil || !ok {
		t.Fatalf("a decision under the new active version: %v, %v; want allowed", ok, err)
	}
}

func TestAnUnknownDecisionOrAnUnpublishedPolicyIsNeverAllowed(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	g := grantAt(w, t, 1, "1.0") // a recorded ALLOW decision, but the policy was never published
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || ok {
		t.Fatalf("an unpublished policy: %v, %v; want not allowed", ok, err)
	}
	w.publish(t, "1.0")
	g.DecisionID = "dec_neverrecorded"
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || ok {
		t.Fatalf("a decision that is not in the Record: %v, %v; want not allowed", ok, err)
	}
}

// E4: a decision that is recorded but is not an ALLOW (here a REJECT) never allows execution, whatever the active policy version is.
func TestARecordedDecisionThatIsNotAnAllowIsNeverAllowed(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	w.publish(t, "1.0")
	g := grantAt(w, t, 1, "1.0")
	g.DecisionID = "dec_rejected01"
	doc := testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value)
		VALUES ($1, $2, jsonb_set($3::jsonb, '{outcome}', '"REJECT"'), 'REJECT', $4, '[]', 'k1', 'aa')`, g.DecisionID, tenant, doc, g.IntentHash); err != nil {
		t.Fatal(err)
	}
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || ok {
		t.Fatalf("a REJECT decision under the active version: %v, %v; want not allowed", ok, err)
	}
}

// INV-12 / REQ-SEC-004: the tenant is the login's. A grant that names another tenant finds neither the decision nor the publication, through this tenant's login.
func TestAnotherTenantsGrantIsNeverAllowedThroughThisTenantsLogin(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	w.publish(t, "1.0")
	g := grantAt(w, t, 1, "1.0")
	g.TenantID = "ten_bb"
	if ok, err := b.DecisionStillAllowed(ctx(t), g); err != nil || ok {
		t.Fatalf("another tenant's grant: %v, %v; want not allowed", ok, err)
	}
	if got, err := b.ActivePolicyVersion(ctx(t), g); err != nil || got != "" {
		t.Fatalf("another tenant's policy: %q, %v; want \"\"", got, err)
	}
}

func TestTheBinderNeedsADeadlineAndItsSources(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	g := grantAt(w, t, 1, "1.0")
	if _, err := b.ActivePolicyVersion(context.Background(), g); err == nil {
		t.Error("a read without a context deadline was made")
	}
	if _, err := b.DecisionStillAllowed(context.Background(), g); err == nil {
		t.Error("a decision read without a context deadline was made")
	}
	if _, err := b.LatestIntentHash(ctx(t), g); !errors.Is(err, ledger.ErrBinderNotWired) {
		t.Errorf("no intent source: %v; want ErrBinderNotWired", err)
	}
	if _, err := b.Plan(ctx(t), g); !errors.Is(err, ledger.ErrBinderNotWired) {
		t.Errorf("no plan source: %v; want ErrBinderNotWired", err)
	}
	if _, err := (&ledger.StoreBinder{}).WritesEnabled(ctx(t), tenant); !errors.Is(err, ledger.ErrBinderNotWired) {
		t.Errorf("no ledger: %v; want ErrBinderNotWired", err)
	}
	if ok, err := b.WritesEnabled(ctx(t), tenant); err != nil || !ok {
		t.Errorf("the kill switch read through the ledger: %v, %v; want writes enabled", ok, err)
	}
}

type fixedSources struct{}

func (fixedSources) LatestIntentHash(context.Context, controller.Grant) (string, error) {
	return intentHash, nil
}
func (fixedSources) Plan(context.Context, controller.Grant) (controller.PlanStep, error) {
	return controller.PlanStep{PlanHash: "sha256:p", Step: 1}, nil
}

func TestTheBinderPassesTheIntentAndPlanReadsThroughToTheirSources(t *testing.T) {
	w := newWorld(t)
	b := w.storeBinder()
	b.Intents, b.Plans = fixedSources{}, fixedSources{}
	g := grantAt(w, t, 1, "1.0")
	if h, err := b.LatestIntentHash(ctx(t), g); err != nil || h != intentHash {
		t.Errorf("intent hash %q, %v", h, err)
	}
	if p, err := b.Plan(ctx(t), g); err != nil || p.PlanHash != "sha256:p" {
		t.Errorf("plan %+v, %v", p, err)
	}
	var _ controller.Binder = b
}

// RCV-06, ruling A1437 (REQ-EXE-009, REQ-TRU-014, REQ-RCV-003; INV-12, INV-31, AGENT-08). SYNTHETIC data only. The governed gate asks one read-only question of the effect slot: does it
// already hold an earlier dispatch whose outcome is not resolved? A DISPATCHED slot does. A finding of absence of that epoch read after the slot's last move resolves it; one read before that
// move does not (A945). A slot never reserved holds nothing.

// plantFinding plants a finding row of the slot's epoch 1 through the admin login, `offset` from the slot's last move. Outcome's own writer is tested in outcome/store; only the row matters here.
func (w *world) plantFinding(t *testing.T, id, key, state, offset string) {
	t.Helper()
	if _, err := w.admin.Exec(ctx(t), `INSERT INTO effect_slot_finding (tenant_id, finding_id, slot_key, slot_epoch, as_of, read_ref, effect_state)
		SELECT tenant_id, $2, slot_key, slot_epoch, updated_at + $5::interval, 'evt_synthetic', $4 FROM effect_slot WHERE tenant_id = $1 AND slot_key = $3 AND slot_epoch = 1`,
		tenant, id, key, state, offset); err != nil {
		t.Fatalf("plant finding: %v", err)
	}
}

func TestA1437ADispatchedSlotHoldsAnUnresolvedEarlierDispatch(t *testing.T) {
	w := newWorld(t)
	g := slotGrant(w, t, 1, "orig:TX1")
	if res, err := w.led.Spend(ctx(t), governedSpend(g, "REVERSE_FAILED_DEBIT")); err != nil || !res.Spent {
		t.Fatalf("spend: %+v, %v", res, err)
	}
	r := w.storeBinder()
	if held, err := r.SlotUnresolved(ctx(t), tenant, "orig:TX1"); err != nil || !held {
		t.Fatalf("a DISPATCHED slot: held %v, %v; want held", held, err)
	}
	// A finding of absence read before the slot's last move says nothing about this dispatch (A945).
	w.plantFinding(t, "fnd_early", "orig:TX1", "EFFECT_ABSENT_CONFIRMED", "-1 second")
	if held, err := r.SlotUnresolved(ctx(t), tenant, "orig:TX1"); err != nil || !held {
		t.Fatalf("an absence read before the last move: held %v, %v; want still held", held, err)
	}
	// A finding of absence read after it resolves the slot: the earlier dispatch is known not to have taken effect.
	w.plantFinding(t, "fnd_late", "orig:TX1", "EFFECT_ABSENT_CONFIRMED", "1 second")
	if held, err := r.SlotUnresolved(ctx(t), tenant, "orig:TX1"); err != nil || held {
		t.Fatalf("an absence read after the last move: held %v, %v; want not held", held, err)
	}
	if n := w.countOf(t, `SELECT count(*) FROM effect_slot WHERE tenant_id = $1 AND slot_key = 'orig:TX1' AND state = 'DISPATCHED'`, tenant); n != 1 {
		t.Errorf("the read changed the slot: DISPATCHED rows = %d, want 1", n)
	}
}

func TestA1437ASlotNeverReservedHoldsNothing(t *testing.T) {
	w := newWorld(t)
	if held, err := w.storeBinder().SlotUnresolved(ctx(t), tenant, "orig:NONE"); err != nil || held {
		t.Fatalf("held %v, %v; want not held and no error", held, err)
	}
}

// A1437: a binder with no login, a call with no deadline or no key is an error, never an answer. The tenant is the login's own: another tenant's slot is never read (row-level security).
func TestA1437ASlotReadWithNoLoginOrNoDeadlineIsAnErrorNeverAnAnswer(t *testing.T) {
	w := newWorld(t)
	noLogin := w.storeBinder()
	noLogin.Pool = nil
	if held, err := noLogin.SlotUnresolved(ctx(t), tenant, "orig:TX1"); err == nil || held {
		t.Errorf("no login: held %v, %v; want an error", held, err)
	}
	if held, err := w.storeBinder().SlotUnresolved(context.Background(), tenant, "orig:TX1"); err == nil || held {
		t.Errorf("no deadline: held %v, %v; want an error", held, err)
	}
	if held, err := w.storeBinder().SlotUnresolved(ctx(t), tenant, ""); err == nil || held {
		t.Errorf("an empty key: held %v, %v; want an error", held, err)
	}
}

// EXE-05 (REQ-EXE-009, INV-31, INV-37): SlotHeld answers what the spend of a new grant would meet. A DISPATCHED slot is held, and stays held after a finding of absence, because the finding does not
// release it: the spend still refuses. An APPLIED slot is held too. A slot never reserved, and one that was released, are free.
func TestSlotHeldAnswersWhatTheSpendWouldMeet(t *testing.T) {
	w := newWorld(t)
	r := w.storeBinder()
	want := func(what string, held bool) {
		t.Helper()
		if got, err := r.SlotHeld(ctx(t), tenant, "orig:TX1"); err != nil || got != held {
			t.Fatalf("%s: held %v, %v; want %v", what, got, err, held)
		}
	}
	want("never reserved", false)
	if res, err := w.led.Spend(ctx(t), governedSpend(slotGrant(w, t, 1, "orig:TX1"), "SYNTHETIC_ONCE")); err != nil || !res.Spent {
		t.Fatalf("spend: %+v, %v", res, err)
	}
	want("dispatched", true)
	w.plantFinding(t, "fnd_absent", "orig:TX1", "EFFECT_ABSENT_CONFIRMED", "1 second")
	want("dispatched, the effect found absent", true)
	if res, err := w.led.Spend(ctx(t), governedSpend(slotGrant(w, t, 2, "orig:TX1"), "SYNTHETIC_ONCE")); err != nil || res.Spent || res.SlotAnswer == "" {
		t.Fatalf("the spend of a second grant: %+v, %v; want refused by the slot", res, err)
	}
	for state, held := range map[string]bool{"APPLIED": true, "UNKNOWN": true, "RELEASED": false} {
		tx, err := w.admin.Begin(ctx(t))
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{`SET LOCAL session_replication_role = replica`, `ALTER TABLE effect_slot DROP CONSTRAINT IF EXISTS effect_slot_release_evidence`, `UPDATE effect_slot SET state = '` + state + `'`} { // planted: only the read is tested
			if _, err := tx.Exec(ctx(t), q); err != nil {
				t.Fatalf("%s: %v", state, err)
			}
		}
		if err := tx.Commit(ctx(t)); err != nil {
			t.Fatal(err)
		}
		want(state, held)
	}
	r.Pool = nil
	if held, err := r.SlotHeld(ctx(t), tenant, "orig:TX1"); err == nil || held {
		t.Errorf("no login: held %v, %v; want an error", held, err)
	}
	if held, err := w.storeBinder().SlotHeld(context.Background(), tenant, "orig:TX1"); err == nil || held {
		t.Errorf("no deadline: held %v, %v; want an error", held, err)
	}
}
