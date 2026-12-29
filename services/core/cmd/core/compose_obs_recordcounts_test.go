package main

// OBS-01 wiring · REQ-OBS-001, PERD 44.1, SoT 49, INV-14, AGENT-13, AGENT-21: the ten Record-derived counters are exposed by the composed core on its one registry and are counted only
// from the rows the Record reader returns, once, per tenant. Rows are SYNTHETIC. The reader is a real function over rows; no mock library.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

var rcwNames = []string{
	alerting.MetricTrustOutcome, alerting.MetricGrantVoided, alerting.MetricHandedToPerson, alerting.MetricClarification,
	alerting.MetricUnknownState, alerting.MetricPostconditionUnverified, alerting.MetricContradictionFreeze,
	alerting.MetricInjectionDetected, alerting.MetricInputDeduplicated, alerting.MetricCallbackFailures,
}

func rcwRow(seq int64, typ, body, payload string) chain.Row {
	r := chain.Row{Seq: seq, EventType: typ, Body: body}
	if payload != "" {
		r.Payload = &payload
	}
	return r
}

func rcwDecision(seq int64, outcome string) chain.Row {
	return rcwRow(seq, "DECISION_MADE", `{}`, `{"decision_outcome":"`+outcome+`"}`)
}

// rcwValue is the exposed value of the series line `want` (name with labels), or -1 when it is not exposed.
func rcwValue(t *testing.T, o *obsMetrics, want string) float64 {
	t.Helper()
	for _, s := range o.std.Reg.Samples() {
		line := s.Name
		if len(s.Labels) == 1 {
			for k, v := range s.Labels {
				line += "{" + k + "=" + v + "}"
			}
		}
		if line == want {
			return s.Value
		}
	}
	return -1
}

func rcwPass(t *testing.T, o *obsMetrics, tenants []string, f *fakeChains) (int, []string) {
	t.Helper()
	var errs []string
	onErr := func(tn string, err error) { errs = append(errs, tn+":"+err.Error()) }
	obs := newRecordObserver(o, tenants, o.observeRecordCounts(tenants, f.read, onErr), time.Minute, onErr)
	return obs.Pass(context.Background()), errs
}

func TestTheComposedCoreExposesTheTenSeriesOnItsRegistry(t *testing.T) {
	o, _ := newObs(t)
	out := obsText(t, o)
	for _, n := range rcwNames {
		if !strings.Contains(out, "# HELP "+n+" ") {
			t.Errorf("%s is not exposed on the core's registry", n)
		}
		if !strings.Contains(out, "# HELP "+n+" NO SOURCE") {
			t.Errorf("%s before a good read must read NO SOURCE, never a clean zero", n)
		}
	}
}

func TestARecordEventOfEachKindMovesItsCounterByExactlyOne(t *testing.T) {
	rows := []chain.Row{
		rcwDecision(1, "ALLOW"),
		rcwRow(2, "GRANT_VOIDED", `{"reason":"`+chain.GrantVoidReasonsV4()[0]+`"}`, ""),
		rcwDecision(3, "ESCALATE"),
		rcwRow(4, "CLARIFICATION_REQUESTED", `{}`, `{"slot":"x"}`),
		rcwRow(5, "VERDICT", `{}`, `{"reason":"POSTCONDITION_UNVERIFIED","verdict":{"verdict":"UNKNOWN"}}`),
		rcwRow(6, "CONTRADICTION_FREEZE_SET", `{}`, ""),
		rcwRow(7, "SECURITY_EVENT", `{"kind":"INJECTION_DETECTED"}`, ""),
		rcwRow(8, "INPUT_DEDUPLICATED", `{}`, ""),
		rcwRow(9, "CALLBACK_FAILED", `{}`, ""),
	}
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": rows}}
	if n, errs := rcwPass(t, o, []string{"ten_aa"}, f); n != 0 || len(errs) != 0 {
		t.Fatalf("pass: %d failed, %v", n, errs)
	}
	for _, want := range []string{
		"noema_trust_outcome_total{outcome=ALLOW}", "noema_trust_outcome_total{outcome=ESCALATE}",
		"noema_grant_voided_total{reason=" + chain.GrantVoidReasonsV4()[0] + "}",
		alerting.MetricHandedToPerson, alerting.MetricClarification, alerting.MetricUnknownState, alerting.MetricPostconditionUnverified,
		alerting.MetricContradictionFreeze, alerting.MetricInjectionDetected, alerting.MetricInputDeduplicated, alerting.MetricCallbackFailures,
	} {
		if got := rcwValue(t, o, want); got != 1 {
			t.Errorf("%s = %v, want exactly 1", want, got)
		}
	}
	if out := obsText(t, o); strings.Contains(out, "NO SOURCE") && strings.Contains(out, "# HELP "+alerting.MetricTrustOutcome+" NO SOURCE") {
		t.Errorf("after a good pass the counters must be live")
	}
}

func TestAReplayThatAppendsNothingCountsNothing(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {rcwDecision(1, "ESCALATE"), rcwRow(2, "CALLBACK_FAILED", `{}`, "")}}}
	for i := 0; i < 4; i++ {
		rcwPass(t, o, []string{"ten_aa"}, f)
	}
	for _, n := range []string{alerting.MetricHandedToPerson, alerting.MetricCallbackFailures, "noema_trust_outcome_total{outcome=ESCALATE}"} {
		if got := rcwValue(t, o, n); got != 1 {
			t.Errorf("%s = %v after 4 reads of the same rows, want 1", n, got)
		}
	}
}

func TestALabelOutsideTheClosedEnumIsNotCountedUnderANewSeries(t *testing.T) {
	o, _ := newObs(t)
	hostile := "SYNTH_HOSTILE_VALUE_7"
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {rcwDecision(1, hostile), rcwRow(2, "GRANT_VOIDED", `{"reason":"`+hostile+`"}`, "")}}}
	_, errs := rcwPass(t, o, []string{"ten_aa"}, f)
	if len(errs) == 0 {
		t.Errorf("rows that could not be judged were not reported")
	}
	for _, e := range errs {
		if strings.Contains(e, hostile) {
			t.Errorf("the error carries row content: %q", e)
		}
	}
	if out := obsText(t, o); strings.Contains(out, hostile) {
		t.Errorf("a value outside the enum was passed through to the exposition")
	}
	for _, s := range o.std.Reg.Samples() {
		if (s.Name == alerting.MetricTrustOutcome || s.Name == alerting.MetricGrantVoided) && s.Value != 0 {
			t.Errorf("%s %v counted a row that is outside the enum", s.Name, s.Labels)
		}
	}
}

func TestATenantsRowsNeverCountUnderAnotherTenant(t *testing.T) {
	o, _ := newObs(t)
	same := []chain.Row{rcwRow(1, "CALLBACK_FAILED", `{}`, ""), rcwRow(2, "CALLBACK_FAILED", `{}`, "")}
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": same, "ten_bb": same[:1]}}
	rcwPass(t, o, []string{"ten_aa", "ten_bb"}, f)
	if got := rcwValue(t, o, alerting.MetricCallbackFailures); got != 3 {
		t.Errorf("two tenants with the same sequence numbers counted %v, want 3 (their cursors are their own)", got)
	}
	if out := obsText(t, o); strings.Contains(out, "ten_aa") || strings.Contains(out, "ten_bb") || strings.Contains(out, "tenant=") || strings.Contains(out, "tenant_id") {
		t.Errorf("the exposition names a tenant")
	}
	f.rows["ten_bb"] = append(f.rows["ten_bb"], rcwRow(2, "CALLBACK_FAILED", `{}`, ""))
	rcwPass(t, o, []string{"ten_aa", "ten_bb"}, f)
	if got := rcwValue(t, o, alerting.MetricCallbackFailures); got != 4 {
		t.Errorf("a new row of one tenant moved the count to %v, want 4", got)
	}
}

func TestAFailedReadPutsTheCountersBackToNoSource(t *testing.T) {
	o, _ := newObs(t)
	f := &fakeChains{rows: map[string][]chain.Row{"ten_aa": {rcwRow(1, "CALLBACK_FAILED", `{}`, "")}, "ten_bb": nil}}
	rcwPass(t, o, []string{"ten_aa", "ten_bb"}, f)
	f.fail = map[string]bool{"ten_bb": true}
	if n, _ := rcwPass(t, o, []string{"ten_aa", "ten_bb"}, f); n != 1 {
		t.Fatalf("%d tenants failed, want 1", n)
	}
	if out := obsText(t, o); !strings.Contains(out, "# HELP "+alerting.MetricClarification+" NO SOURCE") {
		t.Errorf("a counter is shown live though a tenant's read failed")
	}
}
