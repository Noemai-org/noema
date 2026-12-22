package outcomee2e_test

// OBS-04 item 1: Go benchmarks for the four hot paths (grant issue, grant verify, spend, Record append). They print ns/op and, for each, the exact P50, P95 and P99 of the iterations in
// nanoseconds (the custom metrics p50-ns, p95-ns, p99-ns). Run: cd services/core && go test ./adapters/outcome_e2e -run '^$' -bench OBS04 -benchtime=200x
//
// What the numbers are: SYNTHETIC, on whatever machine runs them, over a local PostgreSQL, with no network hop and no injected fault. They are not a measurement of the SoT 48 targets, which
// stay targets, and nothing here compares a number to a budget or gates on one (P99 "is not yet a gate"). The grant benchmarks run the real trust/grants issuer and verifier; the spend runs
// the real execution/ledger Spend against the real schema; the append runs the real record/chain Appender with the real signers. The grant a spend uses is signed and stored by the same
// stand-in the US-06 stack uses for Trust (it is a fixture, and it decides nothing).

import (
	"bytes"
	"context"
	"fmt"
	"math/rand"
	"sort"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/execution/signing/signingtest"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// lap collects the duration of each iteration on the real clock and reports its exact quantiles.
type lap struct {
	b   *testing.B
	clk clock.System
	d   []float64
}

func newLap(b *testing.B) *lap { return &lap{b: b, d: make([]float64, 0, b.N)} }

func (l *lap) time(fn func()) {
	start := l.clk.Now()
	fn()
	l.d = append(l.d, float64(l.clk.Now().Sub(start)))
}

func (l *lap) report() {
	if len(l.d) == 0 {
		return
	}
	sort.Float64s(l.d)
	at := func(q float64) float64 {
		i := int(q*float64(len(l.d))+0.999999) - 1
		if i < 0 {
			i = 0
		}
		if i >= len(l.d) {
			i = len(l.d) - 1
		}
		return l.d[i]
	}
	l.b.ReportMetric(at(0.50), "p50-ns")
	l.b.ReportMetric(at(0.95), "p95-ns")
	l.b.ReportMetric(at(0.99), "p99-ns")
}

var obsEpoch = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC) // SYNTHETIC

// issuerFixture is the real Trust issuer over an ALLOW decision, with SYNTHETIC keys.
func issuerFixture(tb testing.TB) (*grants.Keys, *grants.Issuer, decide.Decision, grants.Step) {
	tb.Helper()
	keys, err := grants.NewKeys([]grants.Key{{ID: "k1", Secret: bytes.Repeat([]byte{1}, 32)}})
	if err != nil {
		tb.Fatal(err)
	}
	iss, err := grants.NewIssuer(keys, ids.New(clock.NewManual(obsEpoch), rand.New(rand.NewSource(1))), rand.New(rand.NewSource(2)), 10*time.Minute)
	if err != nil {
		tb.Fatal(err)
	}
	r, ok := decide.Admit(decide.IntentView{Version: 2}).Resolved()
	if !ok {
		tb.Fatal("the intent is not resolved")
	}
	d, err := r.Allow(decide.Authority{Technical: decide.Pass, Policy: decide.Pass, Business: decide.Pass})
	if err != nil {
		tb.Fatal(err)
	}
	d, err = d.WithBasis(decide.Basis{PackVersion: "sim.pack@1.0.0", PolicyRules: []decide.PolicyRuleVersion{{RuleID: "sim.pol.default.permit_case_writes", PolicyID: "sim.pol", Version: "3.1"}},
		EvidenceSnapshotID: "snap_01", EvidenceFreshness: []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: obsEpoch.Unix() - 30, Source: "sim.src.ledger", AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitBySource}}, EvaluatedAt: obsEpoch.Unix()})
	if err != nil {
		tb.Fatal(err)
	}
	perm, err := reconcile.NewFreezeGate(nil).PermitTarget(false, "sim.cap.create_escalation_case", "sim.transaction:TX88213")
	if err != nil {
		tb.Fatal(err)
	}
	sha := func(c string) contracts.CommonV1Hash {
		return contracts.CommonV1Hash("sha256:" + string(bytes.Repeat([]byte(c), 64)))
	}
	step := grants.Step{Permission: perm, TenantID: "ten_aa", CorrelationID: "corr_ABC123", DecisionID: "dec_01", PrincipalID: "usr_88213", IntentHash: sha("1"),
		CapabilityID: "sim.cap.create_escalation_case", TargetRef: "sim.transaction:TX88213", ParamsHash: sha("2"), EvidenceSetHash: sha("3"), PlanHash: sha("4"), PlanStep: 1,
		TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: "sim.transaction:TX88213", Source: "sim.src.ledger", VersionToken: "v7"}}}
	return keys, iss, d, step
}

func BenchmarkOBS04GrantIssue(b *testing.B) {
	_, iss, d, step := issuerFixture(b)
	l := newLap(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.time(func() {
			if _, err := iss.Issue(d, step); err != nil {
				b.Fatal(err)
			}
		})
	}
	b.StopTimer()
	l.report()
}

func BenchmarkOBS04GrantVerify(b *testing.B) {
	keys, iss, d, step := issuerFixture(b)
	g, err := iss.Issue(d, step)
	if err != nil {
		b.Fatal(err)
	}
	l := newLap(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.time(func() {
			if err := keys.Verify(g); err != nil {
				b.Fatal(err)
			}
		})
	}
	b.StopTimer()
	l.report()
}

// benchWorld is the part of the US-06 stack that Spend and the append need: the migrated schema, one tenant, the execution and trust logins, the ledger and the real signers.
type benchWorld struct {
	led   *ledger.Ledger
	trust *trustStandIn
	exec  *pgxpool.Pool
	clk   *tickClock
}

func newBenchWorld(tb testing.TB) *benchWorld {
	tb.Helper()
	admin, dsn := testpg.NewDatabase(tb)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if _, err := db.Migrate(ctx, admin, migrations.FS); err != nil {
		tb.Fatal(err)
	}
	if _, err := admin.Exec(ctx, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic bank A')`, tenant); err != nil {
		tb.Fatal(err)
	}
	exec := testpg.TenantLogin(tb, admin, dsn, "execution_rw", tenant)
	trustPool := testpg.TenantLogin(tb, admin, dsn, "trust_rw", tenant)
	clk := &tickClock{now: time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC)} // SYNTHETIC
	gen := ids.New(clk, nil)
	ring := signingtest.Ring(tb, 1)
	signingtest.Register(tb, admin, ring)
	signers := recordsig.All(tb, admin, "obs04-bench", map[string]chain.Signer{"core-execution": ring})
	led := &ledger.Ledger{Pool: exec, Clock: clk, IDs: gen, Rec: &chain.Appender{Clock: clk, IDs: gen, Signers: signers}, RollbackTimeout: time.Minute, SerializationAttempts: 3}
	execKeys := crypto.NewKeyRing(map[string][]byte{execKeyID: []byte("synthetic-test-key-not-a-secret")})
	return &benchWorld{led: led, exec: exec, clk: clk, trust: &trustStandIn{pool: trustPool, keys: execKeys, clk: clk, led: led, plans: map[string]controller.PlanStep{}}}
}

// letters writes n in the letters a to j (a digit each), because a nonce with a run of more than four digits is refused by the Record's payload guard.
func letters(n int) string {
	s := fmt.Sprintf("%d", n)
	b := []byte(s)
	for i := range b {
		b[i] = 'a' + (b[i] - '0')
	}
	return string(b)
}

// issueFor signs and stores one create grant of its own case: its own correlation and target, so that no two grants share the dispatch budget's key (A3: two dispatches for each key). It is the
// US-06 stand-in's issueCreateAt with the case varied; a fixture, it decides nothing.
func (w *benchWorld) issueFor(ctx context.Context, n int) (grantID, idemKey string, err error) {
	target, corr := fmt.Sprintf("TX%d", n), fmt.Sprintf("corr_ob%d", n)
	params := map[string]any{"transaction_ref": target, "reason_code": reasonCode, "created_by_intent": intentRef, "epoch": int64(1)}
	paramsHash, err := crypto.HashOf(params)
	if err != nil {
		return "", "", err
	}
	now := w.clk.Now()
	g := controller.Grant{SchemaVersion: "1.0", GrantID: fmt.Sprintf("grt_ob%06d", n), DecisionID: fmt.Sprintf("dec_ob%06d", n), PrincipalID: principal, IntentHash: hash(1),
		CapabilityID: bridge.CapCreateEscalationCase, TargetRef: target, ParamsHash: paramsHash, EvidenceSetHash: hash(2), PlanHash: hash(3), PlanStep: int64(n),
		PolicyVersion: policyScope + "@1.0", PackVersion: "fintech@1", NotBefore: now.Add(-time.Minute).Format(time.RFC3339), ExpiresAt: now.Add(time.Hour).Format(time.RFC3339),
		Nonce: "n_ob" + letters(n), SingleUse: true, TenantID: tenant, CorrelationID: corr}
	canon, err := crypto.CanonicalJSON(g)
	if err != nil {
		return "", "", err
	}
	sig, err := w.trust.keys.SignWith(execKeyID, crypto.GrantSigningMessage(canon))
	if err != nil {
		return "", "", err
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO decision_record (decision_id, tenant_id, json, outcome, intent_hash, policy_versions_json, sig_key_id, sig_value) VALUES ($1, $2, $3::jsonb, 'ALLOW', 'sha256:' || repeat('0', 64), '[]', 'k1', 'aa')`,
		g.DecisionID, tenant, testpg.DecisionDocJSON(g.DecisionID, tenant, g.IntentHash, g.PolicyVersion, g.CorrelationID)); err != nil {
		return "", "", err
	}
	if _, err := w.trust.pool.Exec(ctx, `INSERT INTO decision_grant (grant_id, tenant_id, decision_id, nonce, json, policy_id, policy_version, expires_at, sig_key_id, sig_value)
		VALUES ($1, $2, $3, $4, $5::jsonb, $6, '1', $7, $8, $9)`, g.GrantID, tenant, g.DecisionID, g.Nonce, string(canon), policyScope, g.ExpiresAt, execKeyID, sig); err != nil {
		return "", "", err
	}
	key := crypto.IdempotencyKey(crypto.IdempotencyKeyFields{TenantID: tenant, PrincipalID: principal, SubjectRef: target, LogicalAction: "ESCALATE_CASE", ReasonCode: reasonCode, PolicyScope: policyScope, LogicalResolutionEpoch: "1"})
	return g.GrantID, key, nil
}

func BenchmarkOBS04Spend(b *testing.B) {
	w := newBenchWorld(b)
	l := newLap(b)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		b.StopTimer()
		gid, key, err := w.issueFor(ctx, i)
		if err != nil {
			b.Fatal(err)
		}
		sg, err := w.led.Load(ctx, tenant, gid)
		if err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
		l.time(func() {
			res, err := w.led.Spend(ctx, controller.SpendCommand{Grant: sg.Grant, IdempotencyKey: key, LogicalAction: "ESCALATE_CASE"})
			if err != nil || !res.Spent {
				b.Fatalf("spend: %+v %v", res, err)
			}
		})
	}
	b.StopTimer()
	l.report()
}

func BenchmarkOBS04RecordAppend(b *testing.B) {
	w := newBenchWorld(b)
	l := newLap(b)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		l.time(func() {
			tx, err := w.exec.Begin(ctx)
			if err != nil {
				b.Fatal(err)
			}
			if _, err := w.led.Rec.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_SPENT",
				ObjectRef: fmt.Sprintf("grt_obs04%06d", i), Payload: map[string]any{"grant_id": fmt.Sprintf("grt_obs04%06d", i)}}); err != nil {
				_ = tx.Rollback(ctx)
				b.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				b.Fatal(err)
			}
		})
	}
	b.StopTimer()
	l.report()
}

var _ = bridge.CapCreateEscalationCase // the stand-in's grants name this capability
