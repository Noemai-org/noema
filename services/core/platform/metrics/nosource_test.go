package metrics_test

// OBS-06 · REQ-OBS-001 (a must-be-zero metric is evidence only where something counts it), SoT 38.3 and 49, PERD 44.1, AGENT-21 (a metric is diagnostic, never proof). A gate that no component counts
// must never be read as a clean zero. All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
)

func expo(t *testing.T, r *metrics.Registry) string {
	t.Helper()
	var sb strings.Builder
	if err := r.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// REQ-OBS-001: a counter with no source has no sample, in the text or in the series a rule reads, and says so in its own HELP line.
func TestACounterWithNoSourceIsNotExposedAsAZero(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_unsafe_action_total")
	if err := r.MarkNoSource("noema_unsafe_action_total"); err != nil {
		t.Fatal(err)
	}
	out := expo(t, r)
	if strings.Contains(out, "noema_unsafe_action_total 0") {
		t.Fatalf("a counter with no source is exposed as a zero:\n%s", out)
	}
	if !strings.Contains(out, "# HELP noema_unsafe_action_total NO SOURCE") || !strings.Contains(out, "# TYPE noema_unsafe_action_total counter") {
		t.Fatalf("the HELP line must say NO SOURCE:\n%s", out)
	}
	for _, s := range r.Samples() {
		if s.Name == "noema_unsafe_action_total" {
			t.Fatalf("a series is read for a counter with no source: %+v", s)
		}
	}
	if !r.Has("noema_unsafe_action_total") {
		t.Fatal("the family must stay registered, so its rule is not a rule on a missing metric")
	}
	if got := r.NoSource(); len(got) != 1 || got[0] != "noema_unsafe_action_total" {
		t.Fatalf("NoSource() = %v", got)
	}
}

// REQ-OBS-001: the same holds for a counter with labels.
func TestAVectorWithNoSourceIsNotExposedAsAZero(t *testing.T) {
	r := metrics.NewRegistry()
	v, err := r.NewCounterVec("noema_record_chain_break_total", "synthetic", metrics.Label{Name: "kind", Values: []string{"HASH", "UNKNOWN"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.MarkNoSource("noema_record_chain_break_total"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expo(t, r), "# HELP noema_record_chain_break_total NO SOURCE") {
		t.Fatalf("the HELP line must say NO SOURCE:\n%s", expo(t, r))
	}
	c, _ := v.With("HASH")
	c.Inc() // a count on a counter marked as having no source is never hidden
	out := expo(t, r)
	if !strings.Contains(out, `noema_record_chain_break_total{kind="HASH"} 1`) {
		t.Fatalf("a count must show whatever the mark says:\n%s", out)
	}
}

// REQ-OBS-001, AGENT-21: a count on a marked counter is never hidden: the mark describes the absence of a source, and a value is a value.
func TestACountOnACounterWithNoSourceIsExposedWithItsValue(t *testing.T) {
	r := metrics.NewRegistry()
	c := mustCounter(t, r, "noema_unsafe_action_total")
	if err := r.MarkNoSource("noema_unsafe_action_total"); err != nil {
		t.Fatal(err)
	}
	c.Inc()
	if !strings.Contains(expo(t, r), "noema_unsafe_action_total 1\n") {
		t.Fatalf("a count was hidden:\n%s", expo(t, r))
	}
	found := false
	for _, s := range r.Samples() {
		if s.Name == "noema_unsafe_action_total" && s.Value == 1 {
			found = true
		}
	}
	if !found {
		t.Fatal("the series a rule reads must carry the count")
	}
}

// REQ-OBS-001: when a source attaches, the counter is a counter again and is exposed at zero.
func TestClearingTheMarkExposesAZero(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_grant_reuse_total")
	if err := r.MarkNoSource("noema_grant_reuse_total"); err != nil {
		t.Fatal(err)
	}
	if err := r.ClearNoSource("noema_grant_reuse_total"); err != nil {
		t.Fatal(err)
	}
	out := expo(t, r)
	if !strings.Contains(out, "noema_grant_reuse_total 0\n") || strings.Contains(out, "NO SOURCE") {
		t.Fatalf("after the source attached:\n%s", out)
	}
	if len(r.NoSource()) != 0 {
		t.Fatalf("NoSource() = %v", r.NoSource())
	}
}

// REQ-OBS-001: only a registered counter can be marked; a histogram and an unknown name are refused.
func TestOnlyARegisteredCounterCanBeMarked(t *testing.T) {
	r := metrics.NewRegistry()
	if _, err := r.NewHistogram("noema_trust_decision_ms", "h", []float64{1, 2}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"noema_trust_decision_ms", "noema_missing_total", ""} {
		if err := r.MarkNoSource(name); !errors.Is(err, metrics.ErrNoFamily) {
			t.Errorf("MarkNoSource(%q) = %v, want ErrNoFamily", name, err)
		}
		if err := r.ClearNoSource(name); !errors.Is(err, metrics.ErrNoFamily) {
			t.Errorf("ClearNoSource(%q) = %v, want ErrNoFamily", name, err)
		}
	}
}

// REQ-OBS-001: marking twice and clearing a counter that was never marked change nothing and are no error.
func TestMarkingIsIdempotent(t *testing.T) {
	r := metrics.NewRegistry()
	mustCounter(t, r, "noema_unsafe_action_total")
	for i := 0; i < 2; i++ {
		if err := r.MarkNoSource("noema_unsafe_action_total"); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.NoSource()) != 1 {
		t.Fatalf("NoSource() = %v", r.NoSource())
	}
	if err := r.ClearNoSource("noema_unsafe_action_total"); err != nil {
		t.Fatal(err)
	}
	if err := r.ClearNoSource("noema_unsafe_action_total"); err != nil {
		t.Fatalf("clearing a counter that is not marked: %v", err)
	}
}

// OBS-06 · A1790(a) · REQ-OBS-001, AGENT-21: a counter that counts only part of what its gate means keeps its sample (a count is a count) but says PARTIAL in its HELP line, so a zero is never read
// as a clean claim. A counter must be registered to be marked, and a mark needs its text.
func TestAPartialCounterKeepsItsSampleAndSaysPartialInItsHelp(t *testing.T) {
	r := metrics.NewRegistry()
	c := mustCounter(t, r, "noema_signature_invalid_total")
	if err := r.MarkPartial("noema_signature_invalid_total", "counts only what reaches the verifier"); err != nil {
		t.Fatal(err)
	}
	out := expo(t, r)
	if !strings.Contains(out, "# HELP noema_signature_invalid_total PARTIAL: counts only what reaches the verifier ") {
		t.Fatalf("the HELP line must begin with PARTIAL and its note:\n%s", out)
	}
	if !strings.Contains(out, "noema_signature_invalid_total 0\n") {
		t.Fatalf("a partial counter keeps its sample:\n%s", out)
	}
	c.Inc()
	if !strings.Contains(expo(t, r), "noema_signature_invalid_total 1\n") {
		t.Fatal("a count on a partial counter was hidden")
	}
	if got := r.Partial(); len(got) != 1 || got[0] != "noema_signature_invalid_total" {
		t.Fatalf("Partial() = %v", got)
	}
	if err := r.MarkPartial("noema_absent_total", "x"); !errors.Is(err, metrics.ErrNoFamily) {
		t.Errorf("MarkPartial(unregistered) = %v, want ErrNoFamily", err)
	}
	if err := r.MarkPartial("noema_signature_invalid_total", "  "); err == nil {
		t.Error("a partial mark with no note was accepted")
	}
}
