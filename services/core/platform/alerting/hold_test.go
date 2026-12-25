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

// A2154: a held alert is cleared by an operator and never automatically. The rules are evaluated again and again, as a rule engine does, each pass reading the alerts the pass before it left firing: after one breach
// and a restart, no number of clean passes lets the alert go, and no other alert ever starts. The files hold no rule that could end one (a pending time, a time to keep firing, a window).
func TestNothingClearsAHeldAlertByItself(t *testing.T) {
	committed, err := os.ReadFile(rulesFile)
	if err != nil {
		t.Fatal(err)
	}
	rs := rulesOf(string(committed))
	pass := func(reg *metrics.Registry, firing []metrics.Sample) []metrics.Sample {
		var next []metrics.Sample
		for _, r := range rs {
			fired, err := alerting.Evaluate(r.expr, withAlerts{reg, firing})
			if err != nil {
				t.Fatalf("%s: %v", r.alert, err)
			}
			if fired {
				next = append(next, alertSample(r.alert, "firing"))
			}
		}
		return next
	}
	for _, g := range alerting.All() {
		breached := newStd(t)
		bump(t, breached, g)
		firing := pass(breached.Reg, nil)
		clean := newStd(t).Reg // the process restarted: every counter is at zero and stays there
		for n := 0; n < 100; n++ {
			firing = pass(clean, firing)
		}
		if len(firing) != 1 || firing[0].Labels["alertname"] != alertOf(g.Metric) {
			t.Errorf("%s: after a breach, a restart and 100 clean passes the alerts are %v, want its own and no other", g.Metric, firing)
		}
	}
	y := string(committed)
	if n := strings.Count(y, "        for: 0m\n"); n != len(alerting.All()) {
		t.Errorf("%d rules fire at once, want %d", n, len(alerting.All()))
	}
	for _, ends := range []string{" unless ", " and ", "[", "offset"} {
		for _, r := range rs {
			if strings.Contains(r.expr, ends) {
				t.Errorf("%s: the rule holds %q, which can end an alert", r.alert, ends)
			}
		}
	}
	if strings.Contains(y, "keep_firing_for:") {
		t.Error("the rules file gives an alert a time to end")
	}
	if !strings.Contains(y, "never cleared automatically (A2154)") {
		t.Error("the rules file does not say that an alert is never cleared automatically")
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

// REQ-AUD-006, AGENT-21: rows that leave a gap after what was read are an error, and the cursor stays before the gap. The missing event, and those after it, are counted when they are read, and every
// call until then says so too.
func TestAGapInTheRowsIsAnErrorAndTheMissingEventIsStillCounted(t *testing.T) {
	row := func(seq int64) chain.Row { return secRow(seq, "recev_01AAAAAAAAAAAAAAAAAAAAAAAA", "SIGNATURE_INVALID") }
	s := newStd(t)
	if n, err := s.ObserveRecord("ten_aa", []chain.Row{row(2), row(1)}); n != 2 || err != nil {
		t.Fatalf("the first page: counted %d, %v; want 2 and no error", n, err)
	}
	if n, err := s.ObserveRecord("ten_aa", []chain.Row{row(6), row(3), row(5)}); n != 1 || err == nil {
		t.Errorf("a page with a gap at 4: counted %d, %v; want 1 and an error", n, err)
	}
	if n, err := s.ObserveRecord("ten_aa", nil); n != 0 || err == nil {
		t.Errorf("no rows while the gap is open: counted %d, %v; want 0 and still the error", n, err)
	}
	if n, err := s.ObserveRecord("ten_aa", []chain.Row{row(5), row(6)}); n != 0 || err == nil {
		t.Errorf("a page that starts after the gap: counted %d, %v; want 0 and an error", n, err)
	}
	if n, err := s.ObserveRecord("ten_aa", []chain.Row{row(1), row(2), row(3), row(4), row(5), row(6)}); n != 3 || err != nil {
		t.Errorf("the whole chain: counted %d, %v; want the 3 not counted yet and no error", n, err)
	}
}
