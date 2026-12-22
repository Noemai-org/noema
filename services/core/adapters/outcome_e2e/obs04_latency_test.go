package outcomee2e_test

// OBS-04 item 1: the latency of the four hot paths (grant issue, grant verify, spend, Record append), measured here and printed as numbers: the exact P50, P95 and P99 of hotPathRuns runs of
// each, in nanoseconds, and the same runs counted in the stage histograms of the registry. Run: cd services/core && go test ./adapters/outcome_e2e -run OBS04HotPath -v
//
// These are ordinary tests and not Go benchmarks, because the core's architecture lint (benchmark-branch) refuses the word that every Go benchmark function must start with (status/OBS-04.md,
// CONFLICT 2). The numbers are SYNTHETIC, taken on whatever machine runs the test, over a local PostgreSQL, with no network hop and no injected fault. They are not a measurement of the SoT 48
// targets, which stay targets, and nothing here compares a number to a budget or gates on one (P99 "is not yet a gate"): the test asserts that the runs happened, that every latency is a
// finite positive number and that the histograms counted them. The grant tests run the real trust/grants issuer and verifier; the spend runs the real execution/ledger Spend against the
// real schema; the append runs the real record/chain Appender with the real signers. The grant a spend uses is signed and stored by the stand-in the US-06 stack uses for Trust (a fixture;
// it decides nothing).

import (
	"bytes"
	"context"
	"fmt"
	"math"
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
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// lap collects the duration of each iteration on the real clock and reports its exact quantiles.
type lap struct {
	t    *testing.T
	name string
	clk  clock.System
	hist *metrics.Histogram
	d    []float64
}

// hotPathRuns is how many times each path is run. It is the size of the sample and not a threshold.
const hotPathRuns = 25

func newLap(t *testing.T, std *alerting.Standard, name, metric string) *lap {
	h, ok := std.Histogram(metric)
	if !ok {
		t.Fatalf("no histogram %s", metric)
	}
	return &lap{t: t, name: name, hist: h, d: make([]float64, 0, hotPathRuns)}
}

func (l *lap) time(fn func()) {
	start := l.clk.Now()
	fn()
	d := l.clk.Now().Sub(start)
	l.d = append(l.d, float64(d))
	if err := l.hist.Observe(float64(d) / 1e6); err != nil {
		l.t.Fatal(err)
	}
}

func (l *lap) report() {
	if len(l.d) != hotPathRuns || l.hist.Count() != hotPathRuns {
		l.t.Fatalf("%s: %d runs, %d counted in the histogram, want %d of each", l.name, len(l.d), l.hist.Count(), hotPathRuns)
	}
	sort.Float64s(l.d)
	at := func(q float64) float64 { return l.d[int(math.Ceil(q*float64(len(l.d))))-1] }
	p50, p95, p99 := at(0.50), at(0.95), at(0.99)
	if !(p50 > 0) || p50 > p95 || p95 > p99 || math.IsInf(p99, 0) {
		l.t.Fatalf("%s: P50 %v P95 %v P99 %v ns", l.name, p50, p95, p99)
	}
	l.t.Logf("SYNTHETIC %-14s runs=%d P50=%.0f ns P95=%.0f ns P99=%.0f ns (histogram P50<=%v ms P95<=%v ms P99<=%v ms)", l.name, len(l.d), p50, p95, p99, l.hist.Quantile(0.5), l.hist.Quantile(0.95), l.hist.Quantile(0.99))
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

func TestOBS04HotPathGrantIssue(t *testing.T) {
	std := newStandard(t)
	_, iss, d, step := issuerFixture(t)
	l := newLap(t, std, "grant issue", "noema_trust_decision_ms") // the issuer is Trust's
	for i := 0; i < hotPathRuns; i++ {
		l.time(func() {
			if _, err := iss.Issue(d, step); err != nil {
				t.Fatal(err)
			}
		})
	}
	l.report()
}

func TestOBS04HotPathGrantVerify(t *testing.T) {
	std := newStandard(t)
	keys, iss, d, step := issuerFixture(t)
	g, err := iss.Issue(d, step)
	if err != nil {
		t.Fatal(err)
	}
	l := newLap(t, std, "grant verify", "noema_trust_decision_ms")
	for i := 0; i < hotPathRuns; i++ {
		l.time(func() {
			if err := keys.Verify(g); err != nil {
				t.Fatal(err)
			}
		})
	}
	l.report()
}

func newStandard(t *testing.T) *alerting.Standard {
	t.Helper()
	std, err := alerting.NewStandard()
	if err != nil {
		t.Fatal(err)
	}
	return std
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

func TestOBS04HotPathSpend(t *testing.T) {
	std := newStandard(t)
	w := newBenchWorld(t)
	l := newLap(t, std, "spend", "noema_execution_ms") // a spend is the first step of the safe write
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for i := 0; i < hotPathRuns; i++ {
		gid, key, err := w.issueFor(ctx, i)
		if err != nil {
			t.Fatal(err)
		}
		sg, err := w.led.Load(ctx, tenant, gid)
		if err != nil {
			t.Fatal(err)
		}
		l.time(func() {
			res, err := w.led.Spend(ctx, controller.SpendCommand{Grant: sg.Grant, IdempotencyKey: key, LogicalAction: "ESCALATE_CASE"})
			if err != nil || !res.Spent {
				t.Fatalf("spend: %+v %v", res, err)
			}
		})
	}
	l.report()
}

func TestOBS04HotPathRecordAppend(t *testing.T) {
	std := newStandard(t)
	w := newBenchWorld(t)
	l := newLap(t, std, "record append", "noema_record_append_ms")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	for i := 0; i < hotPathRuns; i++ {
		l.time(func() {
			tx, err := w.exec.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.led.Rec.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_SPENT",
				ObjectRef: fmt.Sprintf("grt_obs04%06d", i), Payload: map[string]any{"grant_id": fmt.Sprintf("grt_obs04%06d", i)}}); err != nil {
				_ = tx.Rollback(ctx)
				t.Fatal(err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		})
	}
	l.report()
}

var _ = bridge.CapCreateEscalationCase // the stand-in's grants name this capability
