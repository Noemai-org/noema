package metrics_test

// OBS-04 · REQ-OBS-001 (metrics and alerts), PERD 44.1 (label cardinality rule: enums only, never IDs or PII), SoT 49, AGENT-13 (no correlation or identity in a label), INV-21 (time only
// through the clock). Every test here names the requirement it proves. All data is SYNTHETIC.

import (
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
)

func mustCounter(t *testing.T, r *metrics.Registry, name string) *metrics.Counter {
	t.Helper()
	c, err := r.NewCounter(name, "synthetic")
	if err != nil {
		t.Fatalf("NewCounter(%q): %v", name, err)
	}
	return c
}

// REQ-OBS-001: a counter counts, and is exposed at zero before the first increment (an absent series is not a zero).
func TestACounterIsExposedAtZeroAndCounts(t *testing.T) {
	r := metrics.NewRegistry()
	c := mustCounter(t, r, "noema_unsafe_action_total")
	var sb strings.Builder
	if err := r.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(sb.String(), "noema_unsafe_action_total 0\n") {
		t.Fatalf("a counter must be exposed at 0 before it is used, got:\n%s", sb.String())
	}
	c.Inc()
	c.Add(2)
	if c.Value() != 3 {
		t.Fatalf("Value = %d, want 3", c.Value())
	}
}

// REQ-OBS-001, PERD 44.1: noema_<name>_<unit|total>; a counter ends in _total, a histogram in _ms or _units; nothing else is registered.
func TestNamesFollowThePerdRule(t *testing.T) {
	r := metrics.NewRegistry()
	bad := []string{"unsafe_action_total", "noema_Unsafe_total", "noema__x_total", "noema_x-total", "noema_unsafe_action", "noema_", "", "noema_x total", "noema_x_total\n"}
	for _, n := range bad {
		if _, err := r.NewCounter(n, "h"); !errors.Is(err, metrics.ErrName) {
			t.Errorf("counter %q: err = %v, want ErrName", n, err)
		}
	}
	if _, err := r.NewHistogram("noema_x_total", "h", []float64{1, 2}); !errors.Is(err, metrics.ErrName) {
		t.Errorf("a histogram named _total: err = %v, want ErrName", err)
	}
	if _, err := r.NewHistogram("noema_trust_decision_ms", "h", []float64{1, 2}); err != nil {
		t.Errorf("a histogram named _ms: %v", err)
	}
	if _, err := r.NewHistogram("noema_cost_per_case_units", "h", []float64{1, 2}); err != nil {
		t.Errorf("a histogram named _units: %v", err)
	}
}

func TestADuplicateNameIsRefused(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_a_total")
	if _, err := r.NewCounter("noema_a_total", "h"); !errors.Is(err, metrics.ErrDuplicate) {
		t.Fatalf("err = %v, want ErrDuplicate", err)
	}
	if _, err := r.NewHistogram("noema_a_total", "h", []float64{1}); !errors.Is(err, metrics.ErrDuplicate) && !errors.Is(err, metrics.ErrName) {
		t.Fatalf("a histogram on a counter's name: err = %v", err)
	}
}

// PERD 44.1 "Label cardinality rule: labels never contain IDs or PII. They use enums only." The mutant that accepts free text here is the one the
// brief names (a metric label with free text).
func TestLabelsAreEnumsOnly(t *testing.T) {
	r := metrics.NewRegistry()
	free := []string{"free text with spaces", "ten_01M6GA60M3KHGRA6DTXGWKNK0H", "corr_us06a_01M6GA60M3KH", "12345678", "a-b", "", "x\ny", strings.Repeat("A", 65), "9start"}
	for _, v := range free {
		if _, err := r.NewCounterVec("noema_t_total", "h", metrics.Label{Name: "outcome", Values: []string{"ALLOW", v}}); !errors.Is(err, metrics.ErrLabel) {
			t.Errorf("enum member %q: err = %v, want ErrLabel", v, err)
		}
	}
	// a label whose NAME is an identifier of the correlation chain or of a person cannot be declared at all (AGENT-13, SoT 43.11)
	for _, n := range []string{"correlation_id", "tenant_id", "tenant", "principal", "session_id", "grant_id", "receipt_id", "verdict_id", "case_id", "request_id", "intent_id", "decision_id", "user", "account", "Outcome", "", "a-b"} {
		if _, err := r.NewCounterVec("noema_u_total", "h", metrics.Label{Name: n, Values: []string{"ALLOW"}}); !errors.Is(err, metrics.ErrLabel) {
			t.Errorf("label name %q: err = %v, want ErrLabel", n, err)
		}
	}
	if _, err := r.NewCounterVec("noema_v_total", "h"); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("a vector with no label: err = %v, want ErrLabel", err)
	}
	if _, err := r.NewCounterVec("noema_w_total", "h", metrics.Label{Name: "outcome", Values: nil}); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("a label with no values: err = %v, want ErrLabel", err)
	}
	if _, err := r.NewCounterVec("noema_x_total", "h", metrics.Label{Name: "outcome", Values: []string{"ALLOW", "ALLOW"}}); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("a repeated enum member: err = %v, want ErrLabel", err)
	}
}

// A value outside the declared enum is refused at the call, and nothing is counted under it: a series made from caller text would be unbounded.
func TestAValueOutsideTheEnumIsRefusedAtTheCall(t *testing.T) {
	r := metrics.NewRegistry()
	v, err := r.NewCounterVec("noema_trust_outcome_total", "h", metrics.Label{Name: "outcome", Values: []string{"ALLOW", "REJECT"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.With("ALLOW", "extra"); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("too many values: err = %v", err)
	}
	if _, err := v.With("ten_01M6GA60M3KHGRA6DTXGWKNK0H"); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("an ID as a value: err = %v", err)
	}
	if _, err := v.With("allow"); !errors.Is(err, metrics.ErrLabel) {
		t.Errorf("a case variant: err = %v", err)
	}
	c, err := v.With("ALLOW")
	if err != nil {
		t.Fatal(err)
	}
	c.Inc()
	var n int
	for _, s := range r.Samples() {
		if s.Name == "noema_trust_outcome_total" {
			n++
			if s.Labels["outcome"] != "ALLOW" || s.Value != 1 {
				t.Errorf("sample %+v, want outcome=ALLOW value 1", s)
			}
		}
	}
	if n != 1 {
		t.Fatalf("%d series, want exactly the one that was counted", n)
	}
}

// Histograms: buckets are strictly increasing, positive and finite; an observation that is not a finite non-negative number is refused, not clamped.
func TestHistogramBucketsAndObservationsAreChecked(t *testing.T) {
	r := metrics.NewRegistry()
	for i, b := range [][]float64{nil, {}, {0, 1}, {-1, 1}, {2, 1}, {1, 1}, {1, math.NaN()}, {1, math.Inf(1)}} {
		if _, err := r.NewHistogram("noema_h"+string(rune('a'+i))+"_ms", "h", b); !errors.Is(err, metrics.ErrBuckets) {
			t.Errorf("buckets %v: err = %v, want ErrBuckets", b, err)
		}
	}
	h, err := r.NewHistogram("noema_ok_ms", "h", []float64{10, 20, 50})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []float64{-1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		if err := h.Observe(v); !errors.Is(err, metrics.ErrValue) {
			t.Errorf("Observe(%v): err = %v, want ErrValue", v, err)
		}
	}
	if h.Count() != 0 {
		t.Fatalf("a refused observation was counted: %d", h.Count())
	}
}

// SoT 48: P50, P95 and P99 are read from the buckets. A quantile is the upper bound of the bucket that holds the rank, so it never understates a latency.
func TestQuantilesAreReadFromTheBuckets(t *testing.T) {
	r := metrics.NewRegistry()
	h, err := r.NewHistogram("noema_q_ms", "h", []float64{10, 20, 50, 100})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 90; i++ {
		_ = h.Observe(5)
	}
	for i := 0; i < 5; i++ {
		_ = h.Observe(15)
	}
	for i := 0; i < 4; i++ {
		_ = h.Observe(45)
	}
	_ = h.Observe(90)
	if got := h.Count(); got != 100 {
		t.Fatalf("Count = %d", got)
	}
	for q, want := range map[float64]float64{0.5: 10, 0.9: 10, 0.95: 20, 0.99: 50, 1: 100} {
		if got := h.Quantile(q); got != want {
			t.Errorf("Quantile(%v) = %v, want %v", q, got, want)
		}
	}
	_ = h.Observe(5000) // beyond the last bucket: the quantile says so with +Inf, never a made-up bound
	if got := h.Quantile(1); !math.IsInf(got, 1) {
		t.Errorf("Quantile(1) with an overflow = %v, want +Inf", got)
	}
	empty, _ := r.NewHistogram("noema_e_ms", "h", []float64{1})
	if !math.IsNaN(empty.Quantile(0.5)) {
		t.Errorf("a quantile of nothing must be NaN, got %v", empty.Quantile(0.5))
	}
	if !math.IsNaN(h.Quantile(1.5)) || !math.IsNaN(h.Quantile(-0.1)) {
		t.Errorf("a quantile outside [0,1] must be NaN")
	}
}

// INV-21: Time reads the injected clock, so a test fixes the duration with the manual clock and no real time passes.
func TestTimeUsesTheInjectedClock(t *testing.T) {
	r := metrics.NewRegistry()
	h, err := r.NewHistogram("noema_t_ms", "h", []float64{10, 20, 50})
	if err != nil {
		t.Fatal(err)
	}
	clk := clock.NewManual(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)) // SYNTHETIC
	stop := h.Time(clk)
	clk.Advance(15 * time.Millisecond)
	if err := stop(); err != nil {
		t.Fatal(err)
	}
	if h.Count() != 1 || h.Quantile(0.5) != 20 {
		t.Fatalf("count %d, P50 %v; want one observation of 15 ms in the 20 ms bucket", h.Count(), h.Quantile(0.5))
	}
	stop2 := h.Time(clk)
	if err := stop2(); err != nil { // zero elapsed is a valid observation
		t.Fatal(err)
	}
	if h.Count() != 2 {
		t.Fatalf("count %d, want 2", h.Count())
	}
}

// The text exposition is the Prometheus text format: HELP, TYPE, then the series; a histogram has cumulative buckets, +Inf, _sum and _count. Sorted by name, so two runs agree.
func TestTheTextExposition(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_b_total").Inc()
	v, _ := r.NewCounterVec("noema_a_total", "synthetic", metrics.Label{Name: "outcome", Values: []string{"ALLOW", "REJECT"}})
	c, _ := v.With("REJECT")
	c.Add(4)
	h, _ := r.NewHistogram("noema_c_ms", "synthetic", []float64{10, 20})
	_ = h.Observe(5)
	_ = h.Observe(15)
	_ = h.Observe(500)
	var sb strings.Builder
	if err := r.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	want := `# HELP noema_a_total synthetic
# TYPE noema_a_total counter
noema_a_total{outcome="REJECT"} 4
# HELP noema_b_total synthetic
# TYPE noema_b_total counter
noema_b_total 1
# HELP noema_c_ms synthetic
# TYPE noema_c_ms histogram
noema_c_ms_bucket{le="10"} 1
noema_c_ms_bucket{le="20"} 2
noema_c_ms_bucket{le="+Inf"} 3
noema_c_ms_sum 520
noema_c_ms_count 3
`
	if sb.String() != want {
		t.Fatalf("exposition differs.\ngot:\n%s\nwant:\n%s", sb.String(), want)
	}
}

// Help text is fixed text: a newline in it would break the format, so it is refused.
func TestHelpTextCannotBreakTheFormat(t *testing.T) {
	r := metrics.NewRegistry()
	if _, err := r.NewCounter("noema_x_total", "line one\nnoema_y_total 5"); err == nil {
		t.Fatal("a help text with a newline was accepted")
	}
}

// Concurrency: no lost increment under -race.
func TestConcurrentIncrementsAreNotLost(t *testing.T) {
	r := metrics.NewRegistry()
	c := mustCounter(t, r, "noema_c_total")
	h, _ := r.NewHistogram("noema_c_ms", "h", []float64{1, 2})
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				c.Inc()
				_ = h.Observe(1)
			}
		}()
	}
	wg.Wait()
	if c.Value() != 10000 || h.Count() != 10000 {
		t.Fatalf("counter %d, histogram %d, want 10000 each", c.Value(), h.Count())
	}
}

// A rule needs to tell "the metric exists and has no series yet" (a labelled counter nobody has counted) from "there is no such metric": the first is quiet, the second is an error.
func TestHasTellsAFamilyFromNothing(t *testing.T) {
	r := metrics.NewRegistry()
	if _, err := r.NewCounterVec("noema_v_total", "h", metrics.Label{Name: "kind", Values: []string{"A"}}); err != nil {
		t.Fatal(err)
	}
	if !r.Has("noema_v_total") || r.Has("noema_w_total") || r.Has("") {
		t.Fatal("Has does not tell a registered family from an absent one")
	}
}

type backwards struct{ n int }

func (b *backwards) Now() time.Time {
	b.n++
	return time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC).Add(-time.Duration(b.n) * time.Second)
}
func (b *backwards) After(time.Duration) <-chan time.Time { return nil }

// INV-21 and clock skew: a clock that reads earlier at the stop than at the start gives a negative duration; it is refused and nothing is counted, never clamped to a fast call.
func TestAClockThatRanBackwardsIsAnErrorNotAFastCall(t *testing.T) {
	r := metrics.NewRegistry()
	h, err := r.NewHistogram("noema_skew_ms", "h", []float64{1, 10})
	if err != nil {
		t.Fatal(err)
	}
	stop := h.Time(&backwards{})
	if err := stop(); !errors.Is(err, metrics.ErrValue) {
		t.Fatalf("err = %v, want ErrValue", err)
	}
	if h.Count() != 0 {
		t.Fatalf("a refused observation was counted: %d", h.Count())
	}
}

// A very large observation lands in the overflow bucket and is reported as +Inf by the quantile; the sum stays finite for ordinary values and nothing panics.
func TestAHugeObservationLandsInTheOverflowBucket(t *testing.T) {
	r := metrics.NewRegistry()
	h, _ := r.NewHistogram("noema_big_ms", "h", []float64{1, 10})
	if err := h.Observe(math.MaxFloat64); err != nil {
		t.Fatal(err)
	}
	if !math.IsInf(h.Quantile(0.5), 1) || h.Count() != 1 {
		t.Fatalf("P50 %v count %d", h.Quantile(0.5), h.Count())
	}
}

func TestTheHandlerServesTheExpositionOnGetOnly(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_h_total").Inc()
	h := r.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "noema_h_total 1\n") || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/plain; version=0.0.4") {
		t.Fatalf("GET: %d %q %q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
	}
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(m, "/metrics", strings.NewReader("noema_h_total 99")))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d, want 405", m, rec.Code)
		}
	}
}
