package obs04e2e_test

// OBS-04 on the real US-06 stack (REQ-OBS-001, REQ-OBS-002, REQ-AUD-004, DEBT-02 criterion 2's fixture): per-power timing from the real Execution, Outcome, Record append, Trust issuer and
// Understanding client, read with the simulated clock; the correlation chain of a completed case read back from the Record; and a forged receipt signature taken from the Record to a metric to
// a rule that fires. The faults are the stack's own (the mock case's FaultPlan and a replaced public key), never a mock of a failure (AGENT-12). All data is SYNTHETIC.
//
// No human is told by anything here: the delivery channel and the recipient of DEBT-02 are deferred to pre-production (OD-P-71), and a rule that fires in a test is not an alert that
// reached a person. DEBT-02 stays open.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/outcome/receiptsig"
	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/platform/telemetry/corrcheck"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/understanding"
)

var (
	readersMu sync.Mutex
	readers   = map[*stack]*pgxpool.Pool{}
)

// rows reads the tenant's chain as the record_read login, the one read path into the Record (DEBT-04).
func (s *stack) rows(t *testing.T) []chain.Row {
	t.Helper()
	readersMu.Lock()
	reader := readers[s]
	if reader == nil {
		reader = testpg.TenantLogin(t, s.admin, s.dsn, "record_read", tenant) // one login for each stack: the test database refuses a second role of the same name
		readers[s] = reader
	}
	readersMu.Unlock()
	rows, err := chain.ReadChain(bg(t), reader)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// SoT 48 (P50, P95 and P99 for each stage), REQ-OBS-001. Each power is timed through its real entry point with the stack's simulated clock (INV-21): Execution is Controller.Execute, Outcome is
// Verifier.Verify, the Record is one Appender.Append in its own transaction. The numbers are the simulated clock's (one millisecond for each read); they prove that the stages are measured,
// and are not a measurement of the SoT 48 targets.
func TestOBS04EachPowerIsTimedOnARealFlow(t *testing.T) {
	mc := startMockCase(t)
	s := newStack(t, mc)
	std, err := alerting.NewStandard()
	if err != nil {
		t.Fatal(err)
	}
	hist := func(metric string) interface {
		Count() uint64
		Quantile(float64) float64
	} {
		h, ok := std.Histogram(metric)
		if !ok {
			t.Fatalf("no histogram %s", metric)
		}
		return h
	}
	plan, err := os.ReadFile(faultFixture)
	if err != nil {
		t.Fatal(err)
	}
	s.bench.loadPlan(t, plan)

	grant, err := s.trust.issueCreate(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	exec, _ := std.Histogram("noema_execution_ms")
	stop := exec.Time(s.clk)
	out, err := s.ctl.Execute(bg(t), tenant, grant)
	if err != nil {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if out.Receipt == nil {
		t.Fatalf("no receipt: %+v", out)
	}
	s.bench.advance(t, "after_receipt")

	// Record: one append of a real event, through the Appender, as Execution's role.
	rec, _ := std.Histogram("noema_record_append_ms")
	led, ok := s.ctl.Ledger.(*ledger.Ledger)
	if !ok {
		t.Fatalf("the stack's ledger is %T", s.ctl.Ledger)
	}
	app := led.Rec
	stop = rec.Time(s.clk)
	tx, err := s.pools["execution_rw"].Begin(bg(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := app.Append(bg(t), tx, chain.Event{TenantID: tenant, CorrelationID: correlation, WrittenBy: "core-execution", Actor: "core-execution", EventType: "GRANT_SPENT",
		ObjectRef: "grt_obs04probe", Payload: map[string]any{"grant_id": "grt_obs04probe"}}); err != nil {
		_ = tx.Rollback(bg(t))
		t.Fatal(err)
	}
	if err := tx.Commit(bg(t)); err != nil {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	// Outcome: the settle window is the outcome definition's and is moved first, outside the timer.
	s.clk.jump(time.Duration(s.def.SettleWindowSecs+1) * time.Second)
	req := s.request
	req.ReceiptID = out.Receipt.ReceiptID
	req.VerificationID = "obx_" + strings.TrimPrefix(out.Receipt.ReceiptID, "rcp_")
	oc, _ := std.Histogram("noema_outcome_verify_ms")
	stop = oc.Time(s.clk)
	if _, err := s.v.Verify(bg(t), req); err != nil {
		t.Fatal(err)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}

	for _, m := range []string{"noema_execution_ms", "noema_record_append_ms", "noema_outcome_verify_ms"} {
		h := hist(m)
		if h.Count() != 1 {
			t.Errorf("%s: %d observations, want 1", m, h.Count())
		}
		p50, p95, p99 := h.Quantile(0.5), h.Quantile(0.95), h.Quantile(0.99)
		t.Logf("SYNTHETIC simulated-clock %s: P50 <= %v ms, P95 <= %v ms, P99 <= %v ms", m, p50, p95, p99)
		if !finite(p50) || !finite(p95) || !finite(p99) || p50 > p95 || p95 > p99 || p50 <= 0 {
			t.Errorf("%s: P50 %v P95 %v P99 %v", m, p50, p95, p99)
		}
	}
	var sb strings.Builder
	if err := std.Reg.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"noema_execution_ms_count 1", "noema_record_append_ms_count 1", "noema_outcome_verify_ms_count 1"} {
		if !strings.Contains(sb.String(), m) {
			t.Errorf("the exposition lacks %q", m)
		}
	}
}

// REQ-OBS-002 and SoT 48 ("model-service call, network round trip"): the Understanding client's call is timed with the simulated clock, which the model service stand-in advances, and the call
// carries the correlation chain on the hop: Noema-Correlation-Id and a child traceparent (REQ-AUD-004). A trace identifier is not a metric label.
func TestOBS04TheUnderstandingHopIsTimedAndCarriesTheChain(t *testing.T) {
	std, err := alerting.NewStandard()
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)) // SYNTHETIC
	var gotCorr, gotTrace string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCorr, gotTrace = r.Header.Get(telemetry.CorrelationHeader), r.Header.Get(telemetry.TraceparentHeader)
		clk.Advance(12 * time.Millisecond) // the simulated round trip
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	c, err := understanding.NewClient(understanding.ClientConfig{BaseURL: srv.URL, HTTP: srv.Client(), MaxResponseBytes: 1 << 16})
	if err != nil {
		t.Fatal(err)
	}
	tr, err := telemetry.NewTracer(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	root, err := tr.Root()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(telemetry.WithCorrelation(telemetry.WithTrace(context.Background(), tr, root), correlation), time.Minute)
	defer cancel()
	hop, _ := std.Histogram("noema_understanding_model_call_ms")
	stop := hop.Time(clk)
	_, cerr := c.Compile(ctx, understanding.CompileRequest{CanonicalInput: []byte(`{}`), PackRef: "synthetic@1.0.0"})
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if cerr == nil {
		t.Fatal("the stand-in answers 500: the call must fail")
	}
	if hop.Count() != 1 || hop.Quantile(0.5) != 15 {
		t.Fatalf("count %d, P50 %v, want one observation of 12 ms in the 15 ms bucket", hop.Count(), hop.Quantile(0.5))
	}
	if gotCorr != correlation {
		t.Errorf("the hop carried correlation %q, want %q", gotCorr, correlation)
	}
	if !regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-0[01]$`).MatchString(gotTrace) {
		t.Errorf("the hop carried traceparent %q", gotTrace)
	}
	if fs := corrcheck.CheckSamples(std.Reg.Samples()); len(fs) != 0 {
		t.Errorf("a series carries identity: %+v", fs)
	}
}

// REQ-AUD-004, SoT 43.11: a completed case, read back from the Record as the real emitters wrote it, carries the chain on every event and every link resolves. The negative cases take that
// same chain and break it, and each break is flagged (an event with a broken chain is flagged).
func TestOBS04TheCorrelationChainOfARealCaseIsWholeAndABreakIsFlagged(t *testing.T) {
	mc := startMockCase(t)
	s := newStack(t, mc)
	plan, err := os.ReadFile(faultFixture)
	if err != nil {
		t.Fatal(err)
	}
	s.bench.loadPlan(t, plan)
	rc := s.dispatch(t)
	s.bench.advance(t, "after_receipt")
	if _, err := s.verify(t, rc.ReceiptID); err != nil {
		t.Fatal(err)
	}
	rows := s.rows(t)
	if len(rows) < 7 {
		t.Fatalf("%d events in the Record, want a completed case", len(rows))
	}
	if fs := corrcheck.CheckCorrelation(rows, correlation, true); len(fs) != 0 {
		t.Fatalf("findings on the real case: %+v", fs)
	}
	if fs := corrcheck.CheckChain(rows); len(fs) != 0 {
		t.Fatalf("findings on the real chain: %+v", fs)
	}

	clone := func() []chain.Row { return append([]chain.Row(nil), rows...) }
	indexOf := func(typ string) int {
		for i, r := range rows {
			if r.EventType == typ {
				return i
			}
		}
		t.Fatalf("no %s in the case", typ)
		return -1
	}
	// a missing correlation ID on one event
	broken := clone()
	broken[indexOf("GRANT_SPENT")].CorrelationID = ""
	if fs := corrcheck.CheckCorrelation(broken, correlation, true); len(fs) == 0 {
		t.Error("a GRANT_SPENT without a correlation ID was not flagged")
	}
	// a verdict that points to a receipt that is not in the case
	broken = clone()
	v := indexOf("VERDICT")
	p := strings.Replace(*rows[v].Payload, `"receipt_id": "`+rc.ReceiptID+`"`, `"receipt_id": "rcp_01ZZZZZZZZZZZZZZZZZZZZZZZZ"`, 1)
	if p == *rows[v].Payload {
		p = strings.Replace(*rows[v].Payload, rc.ReceiptID, "rcp_01ZZZZZZZZZZZZZZZZZZZZZZZZ", 1)
	}
	broken[v].Payload = &p
	if fs := corrcheck.CheckCorrelation(broken, correlation, true); len(fs) == 0 {
		t.Error("a VERDICT that names a receipt outside the case was not flagged")
	}
	// the case without its verdict is not a completed case
	if fs := corrcheck.CheckCorrelation(rows[:indexOf("VERDICT")], correlation, true); len(fs) == 0 {
		t.Error("a case without a VERDICT passed as completed")
	}
}

// DEBT-02 criterion 2, the fixture only (REQ-AUD-006, INV-04, AGENT-21): a receipt that does not verify makes Outcome append one SECURITY_EVENT SIGNATURE_INVALID; the Record is read, the
// event is counted, the metric is non-zero and the rule fires. The same read again counts nothing more. NO PERSON IS TOLD: the channel and the recipient are not chosen (OD-P-71).
func TestOBS04AForgedReceiptSignatureTakesTheRecordToTheMetricToTheRule(t *testing.T) {
	mc := startMockCase(t)
	s := newStack(t, mc)
	plan, err := os.ReadFile(faultFixture)
	if err != nil {
		t.Fatal(err)
	}
	s.bench.loadPlan(t, plan)
	std, err := alerting.NewStandard()
	if err != nil {
		t.Fatal(err)
	}
	rule := signatureRule(t)
	rc := s.dispatch(t)
	s.bench.advance(t, "after_receipt")

	if n, err := std.ObserveRecord(tenant, s.rows(t)); err != nil || n != 0 {
		t.Fatalf("before the forgery: counted %d err %v", n, err)
	}
	if fired, err := alerting.Evaluate(rule, std.Reg); err != nil || fired {
		t.Fatalf("before the forgery: fired=%v err=%v", fired, err)
	}

	other, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s.pubs[receiptKeyID] = receiptsig.PublicKey{Key: other, Status: receiptsig.Active} // as if the receipt were forged
	if _, err := s.verify(t, rc.ReceiptID); err != nil {
		t.Fatal(err)
	}
	if n := s.count(t, `SELECT count(*) FROM record_event WHERE event_type = 'SECURITY_EVENT' AND body->>'kind' = 'SIGNATURE_INVALID'`); n != 1 {
		t.Fatalf("the Record holds %d SIGNATURE_INVALID events, want 1", n)
	}

	rows := s.rows(t)
	n, err := std.ObserveRecord(tenant, rows)
	if err != nil || n != 1 {
		t.Fatalf("counted %d err %v, want 1", n, err)
	}
	if fired, err := alerting.Evaluate(rule, std.Reg); err != nil || !fired {
		t.Fatalf("the rule did not fire: fired=%v err=%v", fired, err)
	}
	if n, _ := std.ObserveRecord(tenant, rows); n != 0 {
		t.Fatalf("the same chain read again counted %d more", n)
	}
	if c, _ := std.Counter("noema_signature_invalid_total"); c.Value() != 1 {
		t.Fatalf("counter %d, want 1", c.Value())
	}
	// every other rule stays quiet: one forged receipt is not any gate's breach
	for _, g := range alerting.MustBeZero {
		if len(g.Labels) != 0 {
			continue
		}
		if fired, err := alerting.Evaluate("sum("+g.Metric+") > 0", std.Reg); err != nil || fired {
			t.Errorf("%s: fired=%v err=%v", g.Metric, fired, err)
		}
	}
}

// signatureRule reads the rule's expression from the committed rules file, so the fixture exercises the file, not a copy of it.
func signatureRule(t *testing.T) string {
	t.Helper()
	raw, err := os.ReadFile("../../platform/alerting/rules/noema-must-be-zero.rules.yml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s+expr: (sum\(noema_signature_invalid_total\) > 0 or sum\(ALERTS\{alertname="NoemaSignatureInvalid",alertstate="firing"\}\) > 0)$`).FindStringSubmatch(string(raw))
	if m == nil {
		t.Fatal("the committed rules file has no rule on noema_signature_invalid_total")
	}
	return m[1]
}
