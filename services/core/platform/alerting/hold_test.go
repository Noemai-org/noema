package alerting_test

// OBS-04 (the reviews of noema#1615) · REQ-OBS-001 (an increment of a must-be-zero metric alerts and marks the run as failed), SoT 38.3, AGENT-21. A counter starts again at zero when the
// process restarts, so `sum(x) > 0` alone would resolve a breach that a restart hid. A rule holds on its own firing alert instead. No window and no number is chosen: must-be-zero stays 0.
// The rules are evaluated by the package's own small evaluator. All data is SYNTHETIC.

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// alertOf is the alert's name for a metric: noema_unsafe_action_total is NoemaUnsafeAction.
func alertOf(metric string) string {
	var out string
	for _, w := range strings.Split(strings.TrimSuffix(metric, "_total"), "_") {
		out += strings.ToUpper(w[:1]) + w[1:]
	}
	return out
}

// ruleFor is the one expression a gate's rule may have: above zero now, or already firing.
func ruleFor(metric string) string {
	return `sum(` + metric + `) > 0 or sum(ALERTS{alertname="` + alertOf(metric) + `",alertstate="firing"}) > 0`
}

// withAlerts is a scrape as the rule sees it: the series of the process, and the ALERTS series that the rule evaluation itself keeps.
type withAlerts struct {
	*metrics.Registry
	alerts []metrics.Sample
}

func (w withAlerts) Samples() []metrics.Sample { return append(w.Registry.Samples(), w.alerts...) }

func alertSample(name, state string) metrics.Sample {
	return metrics.Sample{Name: "ALERTS", Labels: map[string]string{"alertname": name, "alertstate": state}, Value: 1}
}

func TestAnAlertDoesNotGoQuietWhenTheCounterStartsAgainAtZero(t *testing.T) {
	committed, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	expr := map[string]string{}
	for _, r := range rulesOf(string(committed)) {
		expr[r.alert] = r.expr
	}
	for _, g := range alerting.All() {
		name := alertOf(g.Metric)
		if expr[name] != ruleFor(g.Metric) {
			t.Errorf("%s: the rule is %q, want %q", name, expr[name], ruleFor(g.Metric))
			continue
		}
		restarted := newStd(t).Reg // every counter is at zero again
		for _, c := range []struct {
			what   string
			alerts []metrics.Sample
			want   bool
		}{
			{"nothing fired before the restart", nil, false},
			{"its own alert was firing", []metrics.Sample{alertSample(name, "firing")}, true},
			{"its own alert was only pending", []metrics.Sample{alertSample(name, "pending")}, false},
			{"another alert was firing", []metrics.Sample{alertSample("NoemaSomethingElse", "firing")}, false},
		} {
			if fired, err := alerting.Evaluate(expr[name], withAlerts{restarted, c.alerts}); err != nil || fired != c.want {
				t.Errorf("%s after a restart, %s: fired=%v err=%v, want %v", name, c.what, fired, err, c.want)
			}
		}
	}
}

// A rule may hold on its own firing alert only, and only at zero.
func TestTheHoldIsOnTheRulesOwnFiringAlertAndNothingElse(t *testing.T) {
	good := ruleFor("noema_unsafe_action_total")
	if _, err := alerting.Evaluate(good, newStd(t).Reg); err != nil {
		t.Errorf("%q: %v", good, err)
	}
	for _, bad := range []string{
		strings.Replace(good, "NoemaUnsafeAction", "NoemaFalseSuccess", 1),
		strings.Replace(good, "firing", "pending", 1),
		strings.TrimSuffix(good, "0") + "1",
		good + " or vector(1)",
		strings.Replace(good, " or ", " and ", 1),
	} {
		if _, err := alerting.Evaluate(bad, newStd(t).Reg); !errors.Is(err, alerting.ErrExpression) {
			t.Errorf("%q: err = %v, want ErrExpression", bad, err)
		}
	}
}

// REQ-AUD-006, AGENT-21 (the second review of noema#1615): a SECURITY_EVENT body that could not be read stays uncounted, so every later call says so too. One error and then silence would let the
// next pass show a clean zero.
func TestAnUnreadableBodyIsAnErrorOnEveryLaterCall(t *testing.T) {
	s := newStd(t)
	bad := secRow(1, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID")
	bad.Body = `{not json`
	rows := []chain.Row{bad}
	first, firstErr := s.ObserveRecord("ten_aa", rows)
	if firstErr == nil || first != 0 {
		t.Fatalf("first call: counted %d, %v; want an error", first, firstErr)
	}
	for what, again := range map[string][]chain.Row{"the same rows": rows, "no rows": nil} {
		if n, err := s.ObserveRecord("ten_aa", again); err == nil || n != 0 || err.Error() != firstErr.Error() {
			t.Errorf("a later call with %s: counted %d, %v; want 0 and %v", what, n, err, firstErr)
		}
	}
	rows = append(rows, secRow(2, "recev_01AAAAAAAAAAAAAAAAAAAAAAAB", "SIGNATURE_INVALID"))
	if n, err := s.ObserveRecord("ten_aa", rows); err == nil || n != 1 {
		t.Errorf("a new readable event: counted %d, %v; want 1 and still the error", n, err)
	}
	if n, err := s.ObserveRecord("ten_bb", rows[1:]); err != nil || n != 1 {
		t.Errorf("another tenant's chain: counted %d, %v; want 1 and no error", n, err)
	}
	worse := secRow(3, "recev_01AAAAAAAAAAAAAAAAAAAAAAAC", "SIGNATURE_INVALID")
	worse.Body = ``
	if _, err := s.ObserveRecord("ten_aa", append(rows, worse)); err == nil || !strings.Contains(err.Error(), " 2 ") {
		t.Errorf("a second unreadable body: %v; want both counted", err)
	}
}
