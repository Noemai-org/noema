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

	qualtier "github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	"github.com/Noemai-org/noema/services/core/trust/grants/granttest"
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
func issuerFixture(tb testing.TB) (*granttest.Keys, *grants.Issuer, decide.Decision, grants.Step) {
	tb.Helper()
	keys := granttest.New(tb, "obs04")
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
	d, err = d.WithBasis(decide.Basis{PackVersion: "sim.pack@1.0.0", PolicyRules: []decide.PolicyRuleVersion{{RuleID: "sim.pol.default.permit_reversals", PolicyID: "sim.pol", Version: "3.1"}},
		EvidenceSnapshotID: "snap_01", EvidenceFreshness: []decide.Freshness{{EvidenceID: "ev_1", EffectiveAt: obsEpoch.Unix() - 30, Source: "sim.src.ledger", AgeSeconds: 30, EffectiveLimitSeconds: 300, LimitSetBy: decide.LimitBySource}}, EvaluatedAt: obsEpoch.Unix()})
	if err != nil {
		tb.Fatal(err)
	}
	perm, err := reconcile.NewFreezeGate(nil).PermitTarget(false, "sim.cap.reverse_failed_debit", "sim.transaction:TX88213")
	if err != nil {
		tb.Fatal(err)
	}
	sha := func(c string) contracts.CommonV1Hash {
		return contracts.CommonV1Hash("sha256:" + string(bytes.Repeat([]byte(c), 64)))
	}
	step := grants.Step{Permission: perm, TenantID: "ten_aa", CorrelationID: "corr_ABC123", DecisionID: "dec_01", PrincipalID: "usr_88213", IntentHash: sha("1"),
		CapabilityID: "sim.cap.reverse_failed_debit", TargetRef: "sim.transaction:TX88213", ParamsHash: sha("2"), EvidenceSetHash: sha("3"), PlanHash: sha("4"), PlanStep: 1,
		TargetVersions: []contracts.DecisionGrantV1TargetVersionsItem{{ResourceRef: "sim.transaction:TX88213", Source: "sim.src.ledger", VersionToken: "v7"}}}
	return keys, iss, d, step
}

func TestOBS04HotPathGrantIssue(t *testing.T) {
	std := newStandard(t)
	_, iss, d, step := issuerFixture(t)
	l := newLap(t, std, "grant issue", "noema_trust_decision_ms") // the issuer is Trust's
	for i := 0; i < hotPathRuns; i++ {
		l.time(func() {
			if _, err := iss.Issue(context.Background(), d, step); err != nil {
				t.Fatal(err)
			}
		})
	}
	l.report()
}

func TestOBS04HotPathGrantVerify(t *testing.T) {
	std := newStandard(t)
	keys, iss, d, step := issuerFixture(t)
	g, err := iss.Issue(context.Background(), d, step)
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

func TestOBS04HotPathSpend(t *testing.T) {
	std := newStandard(t)
	s := newStack(t)
	led := s.ledger(t)
	l := newLap(t, std, "spend", "noema_execution_ms") // a spend is the first step of the safe write
	ctx := within(t, 5*time.Minute)
	for i := 0; i < hotPathRuns; i++ {
		record := fmt.Sprintf("TXL%d", i) // its own record, so no two grants share an idempotency key or a slot
		gid, err := s.trust.issueWriteFor(t, ctx, record)
		if err != nil {
			t.Fatal(err)
		}
		sg, err := led.Load(ctx, tenant, gid)
		if err != nil {
			t.Fatal(err)
		}
		cmd := controller.SpendCommand{Tier: controller.TierCheck{ConnectorRef: s.trust.step.ConnectorRef, Command: s.trust.step.ConnectorCommand, Min: qualtier.Tier(s.trust.step.MinConnectorTier), Need: qualtier.NeedAutonomous}, Grant: sg.Grant, IdempotencyKey: keyOf("fin.transaction:" + record), LogicalAction: logicalWrite, GovernedWrite: true,
			Facts: &controller.DispatchFacts{Mode: "AUTONOMOUS", QualifiedTier: "A", QualificationCurrent: true, Correction: true}}
		l.time(func() {
			res, err := led.Spend(ctx, cmd)
			if err != nil || !res.Spent {
				t.Fatalf("spend: %+v %v", res, err)
			}
		})
	}
	l.report()
}

func TestOBS04HotPathRecordAppend(t *testing.T) {
	std := newStandard(t)
	s := newStack(t)
	led := s.ledger(t)
	l := newLap(t, std, "record append", "noema_record_append_ms")
	ctx := within(t, 5*time.Minute)
	for i := 0; i < hotPathRuns; i++ {
		l.time(func() {
			tx, err := s.pools["execution_rw"].Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := led.Rec.Append(ctx, tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_SPENT",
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
