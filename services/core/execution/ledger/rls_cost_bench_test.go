package ledger_test

// PLT-11 (REQ-SEC-004, REQ-DATA-001; PERD §47 is the budget and is NOT changed here): what row-level security costs on the hot path. Each iteration executes one grant through the
// real Controller and Ledger on Postgres: revalidation, the spend (grant_spend, idempotency_record, the kill-switch and policy reads), the dispatch to a fake target, the receipt,
// and the four Record appends. Row security is on, as in the deployment, or switched OFF for every tenant table in this throwaway database only, with every trigger and constraint
// left in place, so the difference is the policies alone. Nothing here asserts a number: there is no threshold to move (AGENT-16). Run it with
//
//	cd services/core && go test -run '^$' -bench BenchmarkExecuteGrantRowSecurity -benchtime 200x -count 5 ./execution/ledger
//
// All data is SYNTHETIC.

import (
	"fmt"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func BenchmarkExecuteGrantRowSecurity(b *testing.B) {
	for _, rls := range []bool{true, false} {
		name := "Off"
		if rls {
			name = "On"
		}
		b.Run(name, func(b *testing.B) {
			w := benchWorld(b, rls)
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				b.StopTimer()
				g := benchIssue(b, w, i+1)
				b.StartTimer()
				if _, err := w.ctl.Execute(ctx(b), tenant, g.GrantID); err != nil {
					b.Fatalf("execute %s: %v", g.GrantID, err)
				}
			}
		})
	}
}

// benchWorld is newWorld for a benchmark (newWorld takes a *testing.T), with row security optionally switched off on every table that holds a tenant_id.
func benchWorld(b *testing.B, rls bool) *world {
	b.Helper()
	admin, dsn := testpg.NewDatabase(b)
	if _, err := db.Migrate(ctx(b), admin, migrations.FS); err != nil {
		b.Fatal(err)
	}
	if _, err := admin.Exec(ctx(b), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'A')`, tenant); err != nil {
		b.Fatal(err)
	}
	if !rls {
		if _, err := admin.Exec(ctx(b), `DO $$ DECLARE t text; BEGIN
			FOR t IN SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			          WHERE n.nspname = 'public' AND c.relkind = 'r' AND c.relrowsecurity
			LOOP
			  EXECUTE format('ALTER TABLE public.%I NO FORCE ROW LEVEL SECURITY', t);
			  EXECUTE format('ALTER TABLE public.%I DISABLE ROW LEVEL SECURITY', t);
			END LOOP; END $$`); err != nil {
			b.Fatal(err)
		}
	}
	exec := testpg.TenantLogin(b, admin, dsn, "execution_rw", tenant)
	clk := &tickClock{now: time.Date(2026, 10, 27, 9, 0, 0, 0, time.UTC)}
	gen := ids.New(clk, nil)
	keys := crypto.NewKeyRing(map[string][]byte{keyID: []byte("synthetic-test-key-not-a-secret")})
	led := &ledger.Ledger{Pool: exec, Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	params := map[string]any{"transaction_ref": "TX1", "reason_code": "CUSTOMER_DISPUTE_UNRECOGNIZED", "epoch": int64(1)}
	bnd := &binder{l: led, params: params, fields: controller.KeyFields{SubjectRef: "TX1", LogicalAction: "ESCALATE_CASE", ReasonCode: "CUSTOMER_DISPUTE_UNRECOGNIZED",
		PolicyScope: "pol_escalate", LogicalResolutionEpoch: "1"}}
	target := &fakeTarget{admin: admin, answer: controller.TransportResult{Class: controller.TransportAck2xx, ExternalAck: "CASE-1", RawCode: "201"}}
	w := &world{admin: admin, exec: exec, clk: clk, keys: keys, led: led, target: target, bind: bnd, ids: gen}
	ring := signingtest.Ring(b, 1)
	signingtest.Register(b, admin, ring)
	w.ring = ring
	led.Rec.Signers = recordsig.All(b, admin, "ledger-bench", map[string]chain.Signer{"core-execution": ring})
	w.ctl = &controller.Controller{Clock: clk, Keys: keys, Receipts: ring, Grants: led, Bind: bnd, Reval: reval{pass: true}, Ledger: led, Out: target, IDs: gen}
	return w
}

// benchIssue is world.issue for a benchmark: it signs a grant for the binder's plan and stores it with its ALLOW decision, as Trust would.
func benchIssue(b *testing.B, w *world, n int) controller.Grant {
	b.Helper()
	ph, err := crypto.HashOf(w.bind.params)
	if err != nil {
		b.Fatal(err)
	}
	now := w.clk.Now()
	dec := fmt.Sprintf("dec_%04d", n)
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_%04d", n), DecisionID: dec, PrincipalID: principal,
		IntentHash: "sha256:" + fmt.Sprintf("%064d", 1), CapabilityID: capab, TargetRef: "TX1", ParamsHash: ph, EvidenceSetHash: "sha256:" + fmt.Sprintf("%064d", 2),
		PlanHash: "sha256:" + fmt.Sprintf("%064d", 3), PlanStep: 1, TargetVersions: []controller.TargetVersion{{ResourceRef: "case:TX1", Source: "mock-case", VersionToken: "v1"}},
		PolicyVersion: "pol_escalate@1.0", PackVersion: "fin@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: fmt.Sprintf("n_ab3%04d", n), SingleUse: true, TenantID: tenant, CorrelationID: corr}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		b.Fatal(err)
	}
	sig, err := w.keys.SignWith(keyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		b.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(b), `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa') ON CONFLICT (decision_id) DO NOTHING`, g.DecisionID, g.TenantID, testpg.DecisionDocJSON(g.DecisionID, g.TenantID, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		b.Fatal(err)
	}
	if _, err := w.admin.Exec(ctx(b), `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, 'pol_escalate', '1', $6, $7, $8)`, g.GrantID, g.TenantID, g.DecisionID, g.Nonce, string(canon), g.ExpiresAt, keyID, sig); err != nil {
		b.Fatal(err)
	}
	return g
}
