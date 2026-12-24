package alerting_test

// OBS-06 · REQ-OBS-001 (a must-be-zero metric alerts at once, and a zero is evidence only where something counts it), SoT 38.3 and 49, PERD 44.1, AGENT-21, AGENT-02 (a gate with no source is
// written down, never faked). All data is SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
)

func expoOf(t *testing.T, s *alerting.Standard) string {
	t.Helper()
	var sb strings.Builder
	if err := s.Reg.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	return sb.String()
}

// REQ-OBS-001: every gate is either wired or has no source, exactly once, and the two lists name nothing else.
func TestEveryGateIsWiredOrHasNoSourceExactlyOnce(t *testing.T) {
	wired, none := alerting.Sources()
	seen := map[string]int{}
	for _, w := range wired {
		seen[w.Metric]++
		if w.Signal == "" || w.AttachesWhen == "" {
			t.Errorf("wired gate %s names no signal or no attach condition", w.Metric)
		}
	}
	for _, n := range none {
		seen[n.Metric]++
		if len(n.Reason) < 20 {
			t.Errorf("gate %s has no reason for having no source", n.Metric)
		}
	}
	for _, g := range alerting.All() {
		if seen[g.Metric] != 1 {
			t.Errorf("gate %s is listed %d times in the sources; want exactly 1", g.Metric, seen[g.Metric])
		}
		delete(seen, g.Metric)
	}
	for m := range seen {
		t.Errorf("the sources name %s, which is not a gate", m)
	}
}

// REQ-OBS-001, AGENT-21: a production registry reads NO SOURCE for every gate until a source attaches, and never a clean zero.
func TestAProductionRegistryShowsNoGateAsAZeroBeforeASourceAttaches(t *testing.T) {
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	out := expoOf(t, s)
	for _, g := range alerting.All() {
		if len(g.Labels) == 0 && strings.Contains(out, g.Metric+" 0\n") {
			t.Errorf("%s is exposed as a clean zero with no source", g.Metric)
		}
		if !strings.Contains(out, "# HELP "+g.Metric+" NO SOURCE") {
			t.Errorf("%s does not say NO SOURCE", g.Metric)
		}
	}
	if got := len(s.Reg.NoSource()); got != len(alerting.All()) {
		t.Errorf("%d gates marked; want %d", got, len(alerting.All()))
	}
}

// REQ-OBS-001: attaching a wired gate's source makes it a counter at zero; attaching one that has no source is refused and changes nothing.
func TestAttachExposesAZeroForAWiredGateAndRefusesTheRest(t *testing.T) {
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	wired, none := alerting.Sources()
	if len(wired) == 0 || len(none) == 0 {
		t.Fatal("the lists must hold both kinds")
	}
	for _, n := range none {
		if err := s.Attach(n.Metric); !errors.Is(err, alerting.ErrNotWired) {
			t.Errorf("Attach(%s) = %v, want ErrNotWired", n.Metric, err)
		}
	}
	if err := s.Attach("noema_not_a_gate_total"); !errors.Is(err, alerting.ErrNotWired) {
		t.Errorf("Attach(unknown) = %v, want ErrNotWired", err)
	}
	for _, w := range wired {
		if err := s.Attach(w.Metric); err != nil {
			t.Fatalf("Attach(%s): %v", w.Metric, err)
		}
		if !strings.Contains(expoOf(t, s), w.Metric+" 0\n") {
			t.Errorf("%s is not exposed at zero once its source is attached", w.Metric)
		}
	}
	if got := len(s.Reg.NoSource()); got != len(none) {
		t.Errorf("%d gates still marked; want %d", got, len(none))
	}
}

// REQ-OBS-001: a gate with no source keeps its rule: quiet at no series, and it fires the moment anything counts it.
func TestAGateWithNoSourceKeepsItsRuleAndFiresOnACount(t *testing.T) {
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	_, none := alerting.Sources()
	if len(none) == 0 {
		t.Fatal("no gate has no source")
	}
	g := none[0].Metric
	expr := "sum(" + g + ") > 0"
	if fired, err := alerting.Evaluate(expr, s.Reg); err != nil || fired {
		t.Fatalf("a gate with no source: fired=%v err=%v; want quiet and no error (the metric exists)", fired, err)
	}
	c, ok := s.Counter(g)
	if !ok {
		t.Skipf("%s is labelled", g)
	}
	c.Inc()
	if fired, err := alerting.Evaluate(expr, s.Reg); err != nil || !fired {
		t.Fatalf("after a count: fired=%v err=%v; want fired", fired, err)
	}
}

// REQ-OBS-001: the sources document is read strictly.
func TestASourcesDocumentIsReadStrictly(t *testing.T) {
	good := `{"wired":[{"metric":"noema_a_total","signal":"s","attaches_when":"w"}],"no_source":[{"metric":"noema_b_total","reason":"a reason that is long enough"}]}`
	if _, _, err := alerting.ParseSources([]byte(good)); err != nil {
		t.Fatalf("a good document: %v", err)
	}
	bad := map[string]string{
		"unknown member": `{"wired":[],"no_source":[],"extra":1}`,
		"two documents":  good + good,
		"empty":          `{"wired":[],"no_source":[]}`,
		"listed twice":   `{"wired":[{"metric":"noema_a_total","signal":"s","attaches_when":"w"}],"no_source":[{"metric":"noema_a_total","reason":"a reason that is long enough"}]}`,
		"bad name":       `{"wired":[{"metric":"a","signal":"s","attaches_when":"w"}],"no_source":[]}`,
		"no signal":      `{"wired":[{"metric":"noema_a_total","signal":"","attaches_when":"w"}],"no_source":[]}`,
		"no reason":      `{"wired":[],"no_source":[{"metric":"noema_b_total","reason":""}]}`,
		"not json":       `nope`,
	}
	for name, doc := range bad {
		if _, _, err := alerting.ParseSources([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// REQ-OBS-001, AGENT-21: a wired gate whose source is down goes back to NO SOURCE, so its zero is not read as health; a count it already holds stays visible; only a wired gate can be detached.
func TestDetachReturnsAWiredGateToNoSourceAndKeepsItsCount(t *testing.T) {
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	wired, none := alerting.Sources()
	m := wired[0].Metric
	if err := s.Attach(m); err != nil {
		t.Fatal(err)
	}
	if err := s.Detach(m); err != nil {
		t.Fatalf("Detach(%s): %v", m, err)
	}
	if out := expoOf(t, s); strings.Contains(out, m+" 0\n") || !strings.Contains(out, "# HELP "+m+" NO SOURCE") {
		t.Fatalf("a gate whose source is down reads as a zero:\n%s", out)
	}
	if err := s.Attach(m); err != nil {
		t.Fatal(err)
	}
	c, ok := s.Counter(m)
	if !ok {
		t.Fatalf("%s is labelled", m)
	}
	c.Inc()
	if err := s.Detach(m); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(expoOf(t, s), m+" 1\n") {
		t.Fatal("a count was hidden when the source went down")
	}
	if err := s.Detach(none[0].Metric); !errors.Is(err, alerting.ErrNotWired) {
		t.Errorf("Detach of a gate with no source = %v, want ErrNotWired", err)
	}
	if err := s.Detach("noema_not_a_gate_total"); !errors.Is(err, alerting.ErrNotWired) {
		t.Errorf("Detach of a non-gate = %v, want ErrNotWired", err)
	}
}

const sigPartialHelp = "PARTIAL: counts only receipts refused at write time or handed to the verifier; a forged stored receipt refused earlier is not counted until "

// OBS-06 · A1790(a) · REQ-OBS-001, AGENT-21, INV-04: noema_signature_invalid_total is PARTIAL while a forged stored receipt, refused by outcome/request before the verifier sees it, writes no
// SECURITY_EVENT. Attached, it keeps its sample, and its HELP line says PARTIAL, so its zero is never a clean claim. No other gate is partial.
func TestTheSignatureGateIsPartialAndNeverReadsAsACleanZero(t *testing.T) {
	wired, _ := alerting.Sources()
	var partial []string
	for _, w := range wired {
		if w.Partial != "" {
			partial = append(partial, w.Metric)
		}
	}
	if len(partial) != 1 || partial[0] != "noema_signature_invalid_total" {
		t.Fatalf("partial gates = %v; want exactly noema_signature_invalid_total", partial)
	}
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Attach("noema_signature_invalid_total"); err != nil {
		t.Fatal(err)
	}
	out := expoOf(t, s)
	if !strings.Contains(out, "# HELP noema_signature_invalid_total "+sigPartialHelp) {
		t.Fatalf("the HELP line of the signature gate does not say PARTIAL with the cause:\n%s", out)
	}
	if !strings.Contains(out, "noema_signature_invalid_total 0\n") {
		t.Fatal("a partial gate that is attached keeps its sample")
	}
	if strings.Contains(out, "# HELP noema_grant_reuse_total PARTIAL") {
		t.Fatal("a gate that is complete must not say PARTIAL")
	}
	// Detached, it is NO SOURCE and not PARTIAL: no source outranks a partial one.
	if err := s.Detach("noema_signature_invalid_total"); err != nil {
		t.Fatal(err)
	}
	if out := expoOf(t, s); !strings.Contains(out, "# HELP noema_signature_invalid_total NO SOURCE") || strings.Contains(out, "noema_signature_invalid_total 0\n") {
		t.Fatalf("a detached partial gate must read NO SOURCE:\n%s", out)
	}
}

// REQ-OBS-001: the sources document reads a partial note strictly: an empty note on a gate that names the member is refused, and a no-source gate cannot be partial.
func TestAPartialNoteIsReadStrictly(t *testing.T) {
	good := `{"wired":[{"metric":"noema_a_total","signal":"s","attaches_when":"w","partial":"counts only part of it"}],"no_source":[{"metric":"noema_b_total","reason":"a reason that is long enough"}]}`
	w, _, err := alerting.ParseSources([]byte(good))
	if err != nil || len(w) != 1 || w[0].Partial != "counts only part of it" {
		t.Fatalf("a good document: %v %+v", err, w)
	}
	for name, doc := range map[string]string{
		"empty note":   `{"wired":[{"metric":"noema_a_total","signal":"s","attaches_when":"w","partial":"  "}],"no_source":[]}`,
		"on no_source": `{"wired":[],"no_source":[{"metric":"noema_b_total","reason":"a reason that is long enough","partial":"x"}]}`,
	} {
		if _, _, err := alerting.ParseSources([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// OBS-06 · A1790(c) · SoT 48: the Understanding model-call histogram times the whole call, including the model's own time, which the core cannot separate. Its HELP line says it is not the SoT 48
// budget, so it is never compared to the "excluding model time" row.
func TestTheModelCallHistogramSaysItIncludesTheModelsOwnTime(t *testing.T) {
	s, err := alerting.NewStandard()
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	if err := s.Reg.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	out := sb.String()
	if strings.Contains(out, "noema_understanding_hop_ms") {
		t.Fatal("the old metric name is still exposed")
	}
	i := strings.Index(out, "# HELP noema_understanding_model_call_ms ")
	if i < 0 {
		t.Fatalf("the renamed histogram is not exposed:\n%s", out)
	}
	line := out[i : i+strings.Index(out[i:], "\n")]
	for _, want := range []string{"includes the model's own time", "NOT the SoT 48"} {
		if !strings.Contains(line, want) {
			t.Errorf("the HELP line lacks %q: %s", want, line)
		}
	}
}
