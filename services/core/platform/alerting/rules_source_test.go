package alerting_test

// OBS-06 (the reviews of noema#1615 and noema#1630) · REQ-OBS-001, SoT 38.3 and 49, AGENT-21: a rule on a sum is quiet when the series is absent, so a gate nobody counts, a source that went down
// and a core that cannot be scraped are each an alert of their own. The rules are evaluated by the package's own small evaluator. All data is SYNTHETIC.

import (
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
)

const sourceRulesFile = "rules/noema-no-source.rules.yml"

func sourceRules(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, m := range ruleRe.FindAllStringSubmatch(alerting.SourceRulesYAML(), -1) {
		if _, dup := out[m[2]]; dup {
			t.Errorf("the expression %s has two rules", m[2])
		}
		out[m[2]] = m[1]
	}
	return out
}

func TestTheCommittedSourceRulesFileIsTheGeneratedOne(t *testing.T) {
	if os.Getenv("NOEMA_REGEN_ALERT_RULES") == "1" {
		if err := os.WriteFile(sourceRulesFile, []byte(alerting.SourceRulesYAML()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(sourceRulesFile)
	if err != nil || len(got) == 0 || string(got) != alerting.SourceRulesYAML() {
		t.Fatalf("%s is not the output of alerting.SourceRulesYAML() (%v); regenerate it with NOEMA_REGEN_ALERT_RULES=1 go test ./platform/alerting -run Generated", sourceRulesFile, err)
	}
}

// Every gate names the part that must count it, in the list and in its rule.
func TestEveryGateNamesThePartThatMustCountIt(t *testing.T) {
	by := map[string]string{}
	wired, none := alerting.Sources()
	for _, w := range wired {
		by[w.Metric] = w.CountedBy
	}
	for _, n := range none {
		by[n.Metric] = n.CountedBy
	}
	y := alerting.SourceRulesYAML()
	for _, g := range alerting.All() {
		if by[g.Metric] == "" {
			t.Errorf("%s names no part that must count it", g.Metric)
			continue
		}
		_, rule, ok := strings.Cut(y, "expr: absent("+g.Metric+")\n")
		if rule, _, _ = strings.Cut(rule, "- alert:"); !ok || !strings.Contains(rule, `counted_by: "`+by[g.Metric]+`"`) {
			t.Errorf("%s: its rule does not name %s", g.Metric, by[g.Metric])
		}
	}
}

func TestAGateWithNoSourceAlertsUntilItsSourceAttachesAndAgainWhenItIsDown(t *testing.T) {
	s, err := alerting.NewProduction()
	if err != nil {
		t.Fatal(err)
	}
	fires := func(metric string) bool {
		t.Helper()
		expr := "absent(" + metric + ")"
		if sourceRules(t)[expr] == "" {
			t.Errorf("no rule says that %s has no source", metric)
		}
		on, err := alerting.Evaluate(expr, s.Reg)
		if err != nil {
			t.Errorf("%s: %v", expr, err)
		}
		return on
	}
	for _, g := range alerting.All() {
		if !fires(g.Metric) {
			t.Errorf("%s has no source and no alert says so", g.Metric)
		}
	}
	wired, _ := alerting.Sources()
	for _, w := range wired {
		if err := s.Attach(w.Metric); err != nil {
			t.Fatal(err)
		}
		if fires(w.Metric) {
			t.Errorf("%s is counted, and the alert still says it has no source", w.Metric)
		}
		if err := s.Detach(w.Metric); err != nil {
			t.Fatal(err)
		}
		if !fires(w.Metric) {
			t.Errorf("the source of %s is down and no alert says so", w.Metric)
		}
	}
}

// A core that is not scraped has no series at all: one rule says that, so it is not read as twenty-five gates losing their source.
func TestACoreThatIsNotScrapedAlerts(t *testing.T) {
	expr := "absent(" + alerting.Stages[0].Metric + "_count)"
	if sourceRules(t)[expr] != "NoemaMetricsNotScraped" {
		t.Errorf("no rule NoemaMetricsNotScraped on %s", expr)
	}
	if on, err := alerting.Evaluate(expr, newStd(t).Reg); err != nil || on {
		t.Errorf("a scraped core: fired %v, %v; want quiet", on, err)
	}
	if on, err := alerting.Evaluate(expr, metrics.NewRegistry()); err != nil || !on {
		t.Errorf("no series at all: fired %v, %v; want the alert", on, err)
	}
}
