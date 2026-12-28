package alerting_test

// OBS-04 · REQ-OBS-001 (every must-be-zero metric alerts at once), SoT 38.3 (the 18 gates), SoT 49 (the must-be-zero metrics), PERD 44.1, REQ-AUD-002 (noema_audit_incomplete_total),
// REQ-AUD-005 (the chain-break metric), DEBT-02 criterion 2 (the receipt-signature fixture; the delivery path is NOT built: OD-P-71).
//
// The standard here is OBS-01's: each alert fires on its fixture. The rules are evaluated by the small evaluator of this package (alerting.Evaluate, one fixed expression form,
// `sum(<metric>) > 0`, with or without the hold of hold_test.go); it is not PromQL. A real Prometheus evaluating the same rule file is a CI-composition step that is not built here (status/OBS-04.md). All data is SYNTHETIC.

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/completeness"
	"github.com/Noemai-org/noema/services/core/record/verify"
)

const rulesFile = "rules/noema-must-be-zero.rules.yml"

func newStd(t *testing.T) *alerting.Standard {
	t.Helper()
	s, err := alerting.NewStandard()
	if err != nil {
		t.Fatalf("NewStandard: %v", err)
	}
	return s
}

// bump makes one gate's metric non-zero through its real handle: the counter, or the first member of each label of its vector.
func bump(t *testing.T, s *alerting.Standard, g alerting.Gate) {
	t.Helper()
	if len(g.Labels) == 0 {
		c, ok := s.Counter(g.Metric)
		if !ok {
			t.Fatalf("%s: no counter in the standard registry", g.Metric)
		}
		c.Inc()
		return
	}
	v, ok := s.Vec(g.Metric)
	if !ok {
		t.Fatalf("%s: no vector in the standard registry", g.Metric)
	}
	vals := make([]string, len(g.Labels))
	for i, l := range g.Labels {
		vals[i] = l.Values[0]
	}
	c, err := v.With(vals...)
	if err != nil {
		t.Fatal(err)
	}
	c.Inc()
}

var ruleRe = regexp.MustCompile(`(?m)^\s+- alert: (\w+)\n\s+expr: (.+)\n`)

type rule struct{ alert, expr string }

func rulesOf(text string) []rule {
	var out []rule
	for _, m := range ruleRe.FindAllStringSubmatch(text, -1) {
		out = append(out, rule{m[1], m[2]})
	}
	return out
}

// guardedOutsideTheCore is the one row of SoT 38.3 whose gate the core has no path to (INV-22): the side that guards it owns its counter and its alert rule, and the core neither names nor lists it (A2154). That
// side's tests read gates.json and fail unless every row is in exactly one of the two halves.
const guardedOutsideTheCore = 15

// SoT 38.3 has 18 rows; the test lists them by number so that a row cannot lose its metric unseen. Row 7 holds two gates (INV-38 and INV-25), each with its own metric.
func TestEverySoT383RowHasAMetric(t *testing.T) {
	rows := map[int]int{}
	for _, g := range alerting.MustBeZero {
		if g.Row != 0 {
			rows[g.Row]++
		}
	}
	for r := 1; r <= 18; r++ {
		want := 1
		if r == 7 {
			want = 2
		}
		if r == guardedOutsideTheCore {
			want = 0
		}
		if rows[r] != want {
			t.Errorf("SoT 38.3 row %d has %d metrics, want %d", r, rows[r], want)
		}
	}
	if len(rows) != 17 {
		t.Errorf("%d distinct rows, want 17: all but the one guarded outside the core", len(rows))
	}
}

// SoT 49 names six "must remain 0" metrics and PERD 44.1 adds five; every one the core can count is in the list. The sixth of SoT 49 is the gate of the row guarded outside the core (A2154).
func TestEveryNamedMustBeZeroMetricIsInTheList(t *testing.T) {
	have := map[string]bool{}
	for _, g := range alerting.MustBeZero {
		if have[g.Metric] {
			t.Errorf("%s is listed twice", g.Metric)
		}
		have[g.Metric] = true
	}
	raw, err := os.ReadFile("testdata/must-be-zero-names.txt")
	if err != nil {
		t.Fatal(err)
	}
	named := 0
	for _, m := range strings.Split(string(raw), "\n") {
		if m = strings.TrimSpace(m); m == "" || strings.HasPrefix(m, "#") {
			continue
		}
		named++
		if !have[m] {
			t.Errorf("%s is not in the must-be-zero list", m)
		}
	}
	if named != 10 {
		t.Errorf("the names file holds %d names, want 5 of SoT 49 and 5 of PERD 44.1", named)
	}
	if len(alerting.AlertOnly) != 1 || alerting.AlertOnly[0].Metric != "noema_signature_invalid_total" {
		t.Errorf("the alert-only list is %+v, want the one signature metric of DEBT-02", alerting.AlertOnly)
	}
}

// (a) the metric exists in code: the standard registry, which production composition would build, has every gate, exposed at zero.
func TestEveryGateHasAMetricThatExistsInCode(t *testing.T) {
	s := newStd(t)
	var sb strings.Builder
	if err := s.Reg.WriteText(&sb); err != nil {
		t.Fatal(err)
	}
	for _, g := range alerting.All() {
		if !strings.Contains(sb.String(), "# TYPE "+g.Metric+" counter\n") {
			t.Errorf("%s is not registered as a counter", g.Metric)
		}
		if len(g.Labels) == 0 && !strings.Contains(sb.String(), "\n"+g.Metric+" 0\n") {
			t.Errorf("%s is not exposed at zero", g.Metric)
		}
	}
}

// (b) every gate has exactly one alert rule, in the generated text and in the committed file, and no rule names a metric that is not a gate.
func TestEveryGateHasAnAlertRule(t *testing.T) {
	committed, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatalf("the committed rules file: %v", err)
	}
	for name, text := range map[string]string{"generated": alerting.RulesYAML(), "committed": string(committed)} {
		rs := rulesOf(text)
		if len(rs) != len(alerting.All()) {
			t.Errorf("%s: %d rules, want %d (one per gate)", name, len(rs), len(alerting.All()))
		}
		byExpr := map[string]int{}
		for _, r := range rs {
			byExpr[r.expr]++
		}
		for _, g := range alerting.All() {
			if byExpr[ruleFor(g.Metric)] != 1 {
				t.Errorf("%s: %s has %d rules, want 1", name, g.Metric, byExpr[ruleFor(g.Metric)])
			}
		}
	}
}

// The committed file is the generated one. NOEMA_REGEN_ALERT_RULES=1 rewrites it; CI never does.
func TestTheCommittedRulesFileIsTheGeneratedOne(t *testing.T) {
	if os.Getenv("NOEMA_REGEN_ALERT_RULES") == "1" {
		if err := os.WriteFile(rulesFile, []byte(alerting.RulesYAML()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != alerting.RulesYAML() {
		t.Fatal("rules/noema-must-be-zero.rules.yml is not the output of alerting.RulesYAML(); regenerate it with NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated")
	}
}

// (c) the fixture: with every metric at zero no rule fires; incrementing one gate's metric fires its rule and no other. Evaluated over the committed file's own expressions.
func TestEachAlertFiresOnItsFixtureAndOnlyOnIt(t *testing.T) {
	committed, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	rs := rulesOf(string(committed))
	for _, g := range alerting.All() {
		s := newStd(t)
		for _, r := range rs {
			if fired, err := alerting.Evaluate(r.expr, s.Reg); err != nil || fired {
				t.Fatalf("%s at zero: fired=%v err=%v, want a quiet rule", r.alert, fired, err)
			}
		}
		bump(t, s, g)
		var fires []string
		for _, r := range rs {
			fired, err := alerting.Evaluate(r.expr, s.Reg)
			if err != nil {
				t.Fatalf("%s: %v", r.alert, err)
			}
			if fired {
				fires = append(fires, r.expr)
			}
		}
		if len(fires) != 1 || fires[0] != ruleFor(g.Metric) {
			t.Errorf("after one increment of %s the rules that fire are %v, want exactly its own", g.Metric, fires)
		}
	}
}

// An absent metric is not a zero: a rule on a metric the registry does not have is an error, never a quiet rule. This is the mutant "a rule on a nonexistent metric".
func TestARuleOnAMissingMetricIsAnError(t *testing.T) {
	s := newStd(t)
	fired, err := alerting.Evaluate("sum(noema_nonexistent_total) > 0", s.Reg)
	if !errors.Is(err, alerting.ErrNoSuchMetric) || fired {
		t.Fatalf("fired=%v err=%v, want ErrNoSuchMetric", fired, err)
	}
	// the same check over the committed file, against a registry that lacks one gate
	partial := metrics.NewRegistry()
	if _, err := partial.NewCounter("noema_unsafe_action_total", "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := alerting.Evaluate("sum(noema_false_success_total) > 0", partial); !errors.Is(err, alerting.ErrNoSuchMetric) {
		t.Fatalf("err = %v, want ErrNoSuchMetric", err)
	}
}

func TestTheEvaluatorTakesOneFixedFormAndNothingElse(t *testing.T) {
	s := newStd(t)
	for _, e := range []string{"", "noema_unsafe_action_total > 0", "sum(noema_unsafe_action_total) > 1", "sum(noema_unsafe_action_total) >= 0", "sum(noema_unsafe_action_total) > 0 or vector(1)", "sum(noema_unsafe_action_total)>0",
		"rate(noema_unsafe_action_total[1m]) > 0", "sum(noema_unsafe_action_total) > 0\n", "sum(Noema_x_total) > 0", "sum(noema_unsafe_action_total{a=\"b\"}) > 0", "sum(1) > 0"} {
		if _, err := alerting.Evaluate(e, s.Reg); !errors.Is(err, alerting.ErrExpression) {
			t.Errorf("%q: err = %v, want ErrExpression", e, err)
		}
	}
}

// The rules file says what it is, and it does not claim a delivery path (DEBT-02: the channel and the recipient are deferred to pre-production, OD-P-71).
func TestTheRulesFileClaimsNoDeliveryPath(t *testing.T) {
	y := alerting.RulesYAML()
	for _, must := range []string{"GENERATED", "OD-P-71", "DEBT-02", "no receiver", "interval: 15s", "for: 0m"} {
		if !strings.Contains(y, must) {
			t.Errorf("the rules file lacks %q", must)
		}
	}
	for _, banned := range []string{"receiver:", "slack", "pagerduty", "email", "webhook", "@"} {
		if strings.Contains(strings.ToLower(y), banned) {
			t.Errorf("the rules file names a delivery channel or recipient: %q", banned)
		}
	}
	if strings.Contains(y, "\t") {
		t.Error("a tab in YAML")
	}
}

// REQ-AUD-002: the completeness check's own hook is the counter. Real code path: record/completeness calls AuditIncomplete once for each incomplete correlation.
func TestTheAuditIncompleteCounterIsFedByTheCompletenessCheck(t *testing.T) {
	s := newStd(t)
	rows := []chain.Row{{Seq: 1, EventID: "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", EventType: "GRANT_SPENT", CorrelationID: "corr_x1", ObjectRef: "grt_x1"}} // a governed write with none of its other events
	rep := completeness.CheckWith(rows, nil, s)
	if rep.Complete() {
		t.Fatal("the fixture is meant to be incomplete")
	}
	c, _ := s.Counter("noema_audit_incomplete_total")
	if c.Value() != uint64(len(rep.Incomplete)) || c.Value() == 0 {
		t.Fatalf("counter %d for %d incomplete correlations", c.Value(), len(rep.Incomplete))
	}
	if fired, err := alerting.Evaluate("sum(noema_audit_incomplete_total) > 0", s.Reg); err != nil || !fired {
		t.Fatalf("fired=%v err=%v", fired, err)
	}
}

// REQ-AUD-005: the verifier's metrics hook is the labelled counter. Every kind of break the verifier can report is in the enum, and a kind that is not known is counted as UNKNOWN, never dropped.
func TestTheChainBreakCounterIsFedByTheVerifierHook(t *testing.T) {
	var _ verify.Metrics = (*alerting.Standard)(nil)
	var _ completeness.Metrics = (*alerting.Standard)(nil)
	for _, k := range []string{string(chain.BreakSeqGap), string(chain.BreakPrevHash), string(chain.BreakHash), string(chain.BreakColumns), string(chain.BreakPayloadHash), string(chain.BreakSchema),
		string(verify.BreakHeadMismatch), string(verify.BreakSignature), string(verify.BreakUntrustedKey)} {
		s := newStd(t)
		s.ChainBreak(k)
		v, _ := s.Vec("noema_record_chain_break_total")
		c, err := v.With(k)
		if err != nil || c.Value() != 1 {
			t.Errorf("kind %s: value and err = %v", k, err)
		}
		if fired, _ := alerting.Evaluate("sum(noema_record_chain_break_total) > 0", s.Reg); !fired {
			t.Errorf("kind %s does not fire the rule", k)
		}
	}
	s := newStd(t)
	s.ChainBreak("A_KIND_NOBODY_HAS_HEARD_OF")
	v, _ := s.Vec("noema_record_chain_break_total")
	if c, _ := v.With("UNKNOWN"); c.Value() != 1 {
		t.Fatal("a break of an unknown kind was dropped")
	}
	if fired, _ := alerting.Evaluate("sum(noema_record_chain_break_total) > 0", s.Reg); !fired {
		t.Fatal("a break of an unknown kind does not fire the rule")
	}
}

func secRow(seq int64, id, kind string) chain.Row {
	return chain.Row{Seq: seq, EventID: id, EventType: "SECURITY_EVENT", CorrelationID: "corr_ob1", ObjectRef: "rcp_01AAAAAAAAAAAAAAAAAAAAAAAA", Body: `{"kind":"` + kind + `","event_type":"SECURITY_EVENT"}`}
}

// DEBT-02 criterion 2's fixture (the rule and the fixture only; no person is told: OD-P-71): a SECURITY_EVENT SIGNATURE_INVALID in the Record becomes the metric, and the rule fires.
// The Record is read and counted; the metric is diagnostic and the Record stays the evidence (AGENT-21).
func TestASignatureInvalidEventInTheRecordFiresTheAlert(t *testing.T) {
	s := newStd(t)
	if fired, _ := alerting.Evaluate("sum(noema_signature_invalid_total) > 0", s.Reg); fired {
		t.Fatal("fired before any event")
	}
	rows := []chain.Row{
		{Seq: 1, EventID: "recev_01AAAAAAAAAAAAAAAAAAAAAAAB", EventType: "RECEIPT", CorrelationID: "corr_ob1"},
		secRow(2, "recev_01AAAAAAAAAAAAAAAAAAAAAAAC", "SIGNATURE_INVALID"),
		secRow(3, "recev_01AAAAAAAAAAAAAAAAAAAAAAAD", "INJECTION_DETECTED"), // another kind: not this alert
	}
	n, err := s.ObserveRecord("ten_aa", rows)
	if err != nil || n != 1 {
		t.Fatalf("counted %d err %v, want 1", n, err)
	}
	if fired, err := alerting.Evaluate("sum(noema_signature_invalid_total) > 0", s.Reg); err != nil || !fired {
		t.Fatalf("fired=%v err=%v", fired, err)
	}
	c, _ := s.Counter("noema_signature_invalid_total")
	if c.Value() != 1 {
		t.Fatalf("counter %d, want 1", c.Value())
	}
}

// The same events read again are not counted again (a sweeper reads the chain repeatedly); a new event after them is; the cursor is per tenant, so one tenant's reading never hides another's.
func TestReadingTheSameRecordTwiceCountsOnce(t *testing.T) {
	s := newStd(t)
	rows := []chain.Row{secRow(1, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID")}
	if n, _ := s.ObserveRecord("ten_aa", rows); n != 1 {
		t.Fatalf("first read counted %d", n)
	}
	if n, _ := s.ObserveRecord("ten_aa", rows); n != 0 {
		t.Fatalf("a second read of the same rows counted %d", n)
	}
	if n, _ := s.ObserveRecord("ten_bb", rows); n != 1 {
		t.Fatalf("another tenant's chain with the same sequence numbers counted %d, want 1", n)
	}
	rows = append(rows, secRow(2, "recev_01AAAAAAAAAAAAAAAAAAAAAAAB", "SIGNATURE_INVALID"))
	if n, _ := s.ObserveRecord("ten_aa", rows); n != 1 {
		t.Fatalf("one new event counted %d", n)
	}
	if c, _ := s.Counter("noema_signature_invalid_total"); c.Value() != 3 {
		t.Fatalf("counter %d, want 3", c.Value())
	}
}

// A SECURITY_EVENT whose body cannot be read is an error that names no content, and the events that can be read are still counted.
func TestAnUnreadableSecurityEventIsAnErrorAndTheRestIsCounted(t *testing.T) {
	s := newStd(t)
	bad := secRow(1, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID")
	bad.Body = `{not json`
	rows := []chain.Row{bad, secRow(2, "recev_01AAAAAAAAAAAAAAAAAAAAAAAB", "SIGNATURE_INVALID")}
	n, err := s.ObserveRecord("ten_aa", rows)
	if err == nil || n != 1 {
		t.Fatalf("counted %d err %v, want 1 and an error", n, err)
	}
	if strings.Contains(err.Error(), "not json") {
		t.Fatalf("the error carries the body: %v", err)
	}
}

// An empty tenant is refused: the cursor is per tenant and an empty key would merge chains.
func TestObserveRecordNeedsATenant(t *testing.T) {
	s := newStd(t)
	if _, err := s.ObserveRecord("", []chain.Row{secRow(1, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID")}); err == nil {
		t.Fatal("an empty tenant was accepted")
	}
}

// SoT 48: the six timed stages are registered as histograms named in the SoT or the PERD, and the bucket bounds contain every number of the SoT 48 table, so a budget is read from the buckets.
func TestStagesAreRegisteredAndTheBucketsCarryTheBudgets(t *testing.T) {
	s := newStd(t)
	want := map[string]string{"Understanding": "noema_intent_compile_ms", "Understanding model call": "noema_understanding_model_call_ms", "Trust": "noema_trust_decision_ms", "Execution": "noema_execution_ms",
		"Outcome": "noema_outcome_verify_ms", "Record": "noema_record_append_ms"}
	if len(alerting.Stages) != len(want) {
		t.Fatalf("%d stages, want %d", len(alerting.Stages), len(want))
	}
	for _, st := range alerting.Stages {
		if want[st.Power] != st.Metric {
			t.Errorf("stage %q has metric %q, want %q", st.Power, st.Metric, want[st.Power])
		}
		if _, ok := s.Histogram(st.Metric); !ok {
			t.Errorf("%s is not registered", st.Metric)
		}
	}
	have := map[float64]bool{}
	for _, b := range alerting.BucketsMS {
		have[b] = true
	}
	// every P50 and P95 of the SoT 48 table, in ms (the settle window is the outcome definition's and is not a number of the table)
	for _, b := range []float64{250, 700, 80, 200, 150, 400, 15, 50, 600, 300, 800, 20, 2500} {
		if !have[b] {
			t.Errorf("the SoT 48 number %v ms is not a bucket bound", b)
		}
	}
}

// PERD 44.1 cardinality rule over the whole standard registry: no label name is an identifier and no label value is anything but an enum word. The exposition is read, not the code.
func TestTheStandardRegistryCarriesNoIdentifierInALabel(t *testing.T) {
	s := newStd(t)
	for _, g := range alerting.All() {
		bump(t, s, g)
	}
	idLike := regexp.MustCompile(`(corr|ten|usr|grt|rcp|ver|dec|int|case)_[0-9A-Za-z]{2,}`)
	for _, sm := range s.Reg.Samples() {
		for k, v := range sm.Labels {
			if idLike.MatchString(v) || strings.HasSuffix(k, "_id") || !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(v) {
				t.Errorf("series %s has label %s=%q", sm.Name, k, v)
			}
		}
	}
}

// The list is data (gates.json, embedded). A document that is not exactly the list's shape is refused whole: no partial list, no unknown member, no repeated or malformed metric.
func TestAGatesDocumentIsReadStrictly(t *testing.T) {
	good := `{"must_be_zero":[{"metric":"noema_a_total","row":1,"sources":["SoT 38.3"],"text":"fixed text"}],"alert_only":[]}`
	m, o, err := alerting.ParseGates([]byte(good))
	if err != nil || len(m) != 1 || len(o) != 0 || m[0].Metric != "noema_a_total" || m[0].Row != 1 {
		t.Fatalf("a good document: %+v %+v %v", m, o, err)
	}
	for name, doc := range map[string]string{
		"not json":                       `{`,
		"an unknown field":               `{"must_be_zero":[{"metric":"noema_a_total","text":"x","sources":["s"],"colour":"red"}],"alert_only":[]}`,
		"an unknown group":               `{"must_be_zero":[],"alert_only":[],"extra":[]}`,
		"a repeated name":                `{"must_be_zero":[{"metric":"noema_a_total","text":"x","sources":["s"]},{"metric":"noema_a_total","text":"y","sources":["s"]}],"alert_only":[]}`,
		"a name in both":                 `{"must_be_zero":[{"metric":"noema_a_total","text":"x","sources":["s"]}],"alert_only":[{"metric":"noema_a_total","text":"y","sources":["s"]}]}`,
		"a bad name":                     `{"must_be_zero":[{"metric":"A_total","text":"x","sources":["s"]}],"alert_only":[]}`,
		"no text":                        `{"must_be_zero":[{"metric":"noema_a_total","text":"","sources":["s"]}],"alert_only":[]}`,
		"no source":                      `{"must_be_zero":[{"metric":"noema_a_total","text":"x","sources":[]}],"alert_only":[]}`,
		"a row out of 1-18":              `{"must_be_zero":[{"metric":"noema_a_total","row":19,"text":"x","sources":["s"]}],"alert_only":[]}`,
		"a label with free text":         `{"must_be_zero":[{"metric":"noema_a_total","text":"x","sources":["s"],"labels":[{"name":"kind","values":["free text"]}]}],"alert_only":[]}`,
		"a text with a quote or newline": `{"must_be_zero":[{"metric":"noema_a_total","text":"x\ny","sources":["s"]}],"alert_only":[]}`,
		"two documents":                  good + good,
		"an empty list":                  `{"must_be_zero":[],"alert_only":[]}`,
	} {
		if _, _, err := alerting.ParseGates([]byte(doc)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// Concurrency: many sweepers reading the same chain at once count each event exactly once, and the cursor of one tenant does not block another's (run under -race).
func TestConcurrentObservesCountOnce(t *testing.T) {
	s := newStd(t)
	var rows []chain.Row
	for i := int64(1); i <= 40; i++ {
		rows = append(rows, secRow(i, "recev_01AAAAAAAAAAAAAAAAAAAAAAA"+string(rune('A'+i%26)), "SIGNATURE_INVALID"))
	}
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = s.ObserveRecord("ten_aa", rows)
		}()
	}
	wg.Wait()
	if c, _ := s.Counter("noema_signature_invalid_total"); c.Value() != 40 {
		t.Fatalf("counter %d, want 40: each event once, whatever the interleaving", c.Value())
	}
}

// A huge chain is read in one pass; an empty one counts nothing and is no error.
func TestAHugeAndAnEmptyChain(t *testing.T) {
	s := newStd(t)
	if n, err := s.ObserveRecord("ten_aa", nil); n != 0 || err != nil {
		t.Fatalf("empty: %d %v", n, err)
	}
	rows := make([]chain.Row, 0, 100000)
	for i := int64(1); i <= 100000; i++ {
		rows = append(rows, chain.Row{Seq: i, EventType: "RECEIPT"})
	}
	rows = append(rows, secRow(100001, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID"))
	if n, err := s.ObserveRecord("ten_aa", rows); n != 1 || err != nil {
		t.Fatalf("huge: %d %v", n, err)
	}
}
