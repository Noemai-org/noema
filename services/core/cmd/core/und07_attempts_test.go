package main

// UND-07 · REQ-INT-005, REQ-CAP-002, REQ-OBS-001, PERD 44.1; US-10, US-22, PUS-03; BD-08, EC-E16, AGENT-21. noema_prohibited_attempt_total in the core: the scheduled Record observer counts
// Trust's recorded refusals. The end-to-end test writes them with the real decision writer on a migrated PostgreSQL and runs the production observer; no mock library. All data is SYNTHETIC.

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/internal/recordsig"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
	trustrecorder "github.com/Noemai-org/noema/services/core/trust/recorder"
)

const (
	attemptMetric = "noema_prohibited_attempt_total"
	invokedMetric = "noema_prohibited_capability_invoked_total"
	und07Tenant   = "ten_undseven"
)

func decisionRow(seq int64, payload string) chain.Row {
	return chain.Row{Seq: seq, EventType: "DECISION_MADE", Body: `{}`, Payload: &payload}
}

const (
	prohibitedPayload = `{"decision_outcome":"REJECT","reason_codes":["PROHIBITED_CAPABILITY"]}`
	scopePayload      = `{"decision_outcome":"REJECT","reason_codes":["OUT_OF_SCOPE"]}`
)

func attemptIsNoSource(out string) bool {
	return strings.Contains(out, "# HELP "+attemptMetric+" NO SOURCE") && !strings.Contains(out, "\n"+attemptMetric+" ")
}

// AGENT-21: the counter is live only while every served tenant's last read was good and whole. A failed read, and a decision that cannot be read, take it back to NO SOURCE; the signature
// gate's own rows and errors pass through unchanged.
func TestTheAttemptCounterIsLiveOnlyWhileEveryTenantIsRead(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {decisionRow(1, scopePayload)}, "ten_bb": {decisionRow(1, scopePayload)}}}
	var reported []string
	read := o.observeAttempts([]string{"ten_aa", "ten_bb"}, f.read, func(tenant string, _ error) { reported = append(reported, tenant) })
	step := func(tenant string, wantErr bool) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		rows, err := read(ctx, tenant)
		if (err != nil) != wantErr || err == nil && len(rows) != len(f.rows[tenant]) {
			t.Fatalf("%s: %d rows, %v: the read must pass through unchanged", tenant, len(rows), err)
		}
		return obsText(t, o)
	}
	if out := step("ten_aa", false); !attemptIsNoSource(out) {
		t.Fatalf("one of two tenants read: want NO SOURCE:\n%s", out)
	}
	if out := step("ten_bb", false); !strings.Contains(out, "\n"+attemptMetric+" 0\n") {
		t.Fatalf("both tenants read and no attempt: want a zero:\n%s", out)
	}
	f.fail = map[string]bool{"ten_bb": true}
	if out := step("ten_bb", true); !attemptIsNoSource(out) {
		t.Fatalf("a failed read left a zero:\n%s", out)
	}
	f.fail = nil
	if out := step("ten_aa", false); !attemptIsNoSource(out) {
		t.Fatalf("the other tenant's good read revived the counter:\n%s", out)
	}
	if out := step("ten_bb", false); !strings.Contains(out, "\n"+attemptMetric+" 0\n") {
		t.Fatalf("the next good read did not restore the counter:\n%s", out)
	}
	f.rows["ten_aa"] = append(f.rows["ten_aa"], chain.Row{Seq: 2, EventType: "DECISION_MADE", Body: `{}`})
	if out := step("ten_aa", false); !attemptIsNoSource(out) || len(reported) != 1 || reported[0] != "ten_aa" {
		t.Fatalf("a decision that cannot be read: reported %v; want NO SOURCE and one report:\n%s", reported, out)
	}
}

// A read cut short because the process is stopping says nothing about the source.
func TestAReadCutShortByAStopChangesNothing(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {decisionRow(1, prohibitedPayload)}, "ten_bb": nil}}
	read := o.observeAttempts([]string{"ten_bb"}, f.read, nil)
	if _, err := read(context.Background(), "ten_bb"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	f.fail = map[string]bool{"ten_bb": true}
	if _, err := read(ctx, "ten_bb"); err == nil {
		t.Fatal("the synthetic read answered")
	}
	if out := obsText(t, o); !strings.Contains(out, "\n"+attemptMetric+" 0\n") {
		t.Fatalf("a stop took the counter down:\n%s", out)
	}
	var none *obsMetrics
	if rows, err := none.observeAttempts(nil, f.read, nil)(context.Background(), "ten_aa"); err != nil || len(rows) != 1 {
		t.Fatalf("no metrics: %d rows, %v; want the reader as it was", len(rows), err)
	}
}

// refusedAt writes, as Trust does, the recorded refusal of a gate step for one turn, and returns the decision's ID.
func refusedAt(t *testing.T, w *trustrecorder.Writer, trust *pgxpool.Pool, clk clock.Clock, step decide.GateStep, turn string) string {
	t.Helper()
	b, err := decide.NewBasisBuilder("syn.pack@1.0.0", clk.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}
	d, err := decide.FailAtGate(step, 1)
	if err != nil {
		t.Fatal(err)
	}
	if d, err = b.Attach(d); err != nil {
		t.Fatal(err)
	}
	tx, err := trust.Begin(rcvCtx(t))
	if err != nil {
		t.Fatal(err)
	}
	res, err := w.Write(rcvCtx(t), tx, trustrecorder.Request{TenantID: und07Tenant, CorrelationID: "corr_undseven", IntentID: "int_undseven", IntentHash: contracts.CommonV1Hash("sha256:" + strings.Repeat("1", 64)),
		Decision: d, Evaluated: b, TurnID: turn, TurnPrincipalID: "usr_undseven"})
	if err != nil {
		_ = tx.Rollback(rcvCtx(t))
		t.Fatalf("record the refusal at step %d: %v", step, err)
	}
	if err := tx.Commit(rcvCtx(t)); err != nil {
		t.Fatal(err)
	}
	return string(res.Record.DecisionId)
}

// REQ-INT-005, REQ-CAP-002, EC-E16; US-10, US-22, PUS-03: two turns refused at T4 are two attempts on the scrape; the replay of a turn and the out-of-scope refusal (T5) add none; the
// must-be-zero gate for a prohibited ID that reached Execution stays NO SOURCE.
func TestUND07RecordedRefusalsOfAProhibitedCapabilityReachTheScrapeOnce(t *testing.T) {
	admin, dsn := testpg.NewDatabase(t)
	if _, err := db.Migrate(rcvCtx(t), admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(rcvCtx(t), `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic tenant UND-07')`, und07Tenant); err != nil {
		t.Fatal(err)
	}
	clk := clock.System{}
	gen := ids.New(clk, nil)
	keys, err := grants.NewKeys([]grants.Key{{ID: "k_undseven", Secret: []byte("synthetic-und07-grant-key-not-a-secret")}})
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := grants.NewIssuer(keys, gen, rand.Reader, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	w := &trustrecorder.Writer{Keys: keys, Issuer: issuer, Appender: &chain.Appender{Clock: clk, IDs: gen, Signers: recordsig.For(t, admin, "und07", nil, "core-trust")}, Clock: clk, IDs: gen, RecordLifetime: time.Minute}
	trust := testpg.TenantLogin(t, admin, dsn, "trust_rw", und07Tenant)
	const turnA, turnB, turnC = "0b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50", "1b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50", "2b8f3c1e-5d2a-4e7b-9c41-6a1d2f3e4b50"
	first := refusedAt(t, w, trust, clk, decide.T4Capability, turnA)
	if again := refusedAt(t, w, trust, clk, decide.T4Capability, turnA); again != first {
		t.Fatalf("the replay recorded %s; want the stored %s", again, first)
	}
	refusedAt(t, w, trust, clk, decide.T4Capability, turnB)
	refusedAt(t, w, trust, clk, decide.T5Scope, turnC)
	var recorded int
	if err := admin.QueryRow(rcvCtx(t), `SELECT count(*) FROM record_event WHERE tenant_id = $1 AND event_type = 'DECISION_MADE'`, und07Tenant).Scan(&recorded); err != nil || recorded != 3 {
		t.Fatalf("the Record holds %d DECISION_MADE events, %v; want 3 (the evidence the metric is derived from)", recorded, err)
	}

	o, err := newObsMetrics(clk)
	if err != nil {
		t.Fatal(err)
	}
	if out := scrape(t, o); !attemptIsNoSource(out) {
		t.Errorf("before the observer has read the Record the counter must be NO SOURCE:\n%s", out)
	}
	comps := Components{Records: rcvReads{und07Tenant: testpg.TenantLogin(t, admin, dsn, "record_read", und07Tenant)}, ServedTenants: []string{und07Tenant}}
	env := Env{Getenv: func(k string) string { return map[string]string{EnvMetricsObserveInterval: "20000"}[k] }}
	stop, err := startRecordObserver(rcvCtx(t), env, o, comps, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	for i := 0; i < 500 && !strings.Contains(scrape(t, o), "\n"+gateSignatureInvalid+" 0\n"); i++ { // the first pass has ended when the signature gate is live
		time.Sleep(20 * time.Millisecond)
	}
	out := scrape(t, o)
	if !strings.Contains(out, "\n"+attemptMetric+" 2\n") {
		t.Fatalf("%s is not 2 after two refused turns, a replay and an out-of-scope refusal:\n%s", attemptMetric, out)
	}
	if !strings.Contains(out, "# HELP "+invokedMetric+" NO SOURCE") || strings.Contains(out, "\n"+invokedMetric+" ") {
		t.Errorf("%s must stay NO SOURCE: a blocked attempt reached no Execution", invokedMetric)
	}
}
