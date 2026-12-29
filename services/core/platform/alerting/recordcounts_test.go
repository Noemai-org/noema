package alerting_test

// OBS-01 slice 1 · REQ-OBS-001, PERD 44.1 (labels are enums only), SoT 49; AGENT-13, AGENT-21, INV-21.
// Each metric is derived from rows the Record already holds. All data is SYNTHETIC.

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/alerting"
	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/platform/telemetry/corrcheck"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

func rcRow(seq int64, eventType, body, payload string) chain.Row {
	r := chain.Row{Seq: seq, EventType: eventType, Body: body}
	if payload != "" {
		r.Payload = &payload
	}
	return r
}

func rcDecision(seq int64, outcome string) chain.Row {
	return rcRow(seq, "DECISION_MADE", `{}`, `{"decision_id":"dec_synth01","decision_outcome":"`+outcome+`","reason_codes":["syn.reason.x"]}`)
}

func rcVerdict(seq int64, verdict, reason string) chain.Row {
	return rcRow(seq, "VERDICT", `{}`, `{"reason":"`+reason+`","verdict":{"verdict":"`+verdict+`","receipt_id":"rcp_synth01"},"verification_id":"vrf_synth01"}`)
}

func newRC(t *testing.T) (*metrics.Registry, *alerting.RecordCounts) {
	t.Helper()
	reg := metrics.NewRegistry()
	rc, err := alerting.NewRecordCounts(reg)
	if err != nil {
		t.Fatal(err)
	}
	if err := rc.SetLive(true); err != nil {
		t.Fatal(err)
	}
	return reg, rc
}

// rcValue is the exposed value of name with exactly the labels given, or -1 when no such series is exposed.
func rcValue(reg *metrics.Registry, name string, kv ...string) float64 {
next:
	for _, s := range reg.Samples() {
		if s.Name != name || len(s.Labels) != len(kv)/2 {
			continue
		}
		for i := 0; i < len(kv); i += 2 {
			if s.Labels[kv[i]] != kv[i+1] {
				continue next
			}
		}
		return s.Value
	}
	return -1
}

var rcNames = []string{
	alerting.MetricTrustOutcome, alerting.MetricGrantVoided, alerting.MetricHandedToPerson, alerting.MetricClarification,
	alerting.MetricUnknownState, alerting.MetricPostconditionUnverified, alerting.MetricContradictionFreeze,
	alerting.MetricInjectionDetected, alerting.MetricInputDeduplicated, alerting.MetricCallbackFailures,
}

// REQ-OBS-001: every slice-1 metric exists under the exact name SoT 49 gives, and is exposed once its source is live.
func TestEverySliceOneMetricExistsUnderItsExactName(t *testing.T) {
	want := []string{"noema_trust_outcome_total", "noema_grant_voided_total", "noema_escalation_total", "noema_clarification_total", "noema_unknown_state_total",
		"noema_postcondition_unverified_total", "noema_contradiction_freeze_total", "noema_injection_detected_total", "noema_case_deduplicated_total", "noema_callback_delivery_failures_total"}
	reg, _ := newRC(t)
	for i, n := range want {
		if rcNames[i] != n {
			t.Errorf("constant %d is %q, want %q", i, rcNames[i], n)
		}
		if !reg.Has(n) {
			t.Errorf("%s is not registered", n)
		}
	}
}

// PERD 44.1: a counter that nothing counts is not a clean zero. Until SetLive(true) the unlabelled counters read NO SOURCE.
func TestBeforeTheSourceIsLiveNothingReadsAsAZero(t *testing.T) {
	reg := metrics.NewRegistry()
	if _, err := alerting.NewRecordCounts(reg); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{alerting.MetricHandedToPerson, alerting.MetricClarification, alerting.MetricUnknownState} {
		if v := rcValue(reg, n); v != -1 {
			t.Errorf("%s shows %v before its source is live", n, v)
		}
	}
	var out strings.Builder
	_ = reg.WriteText(&out)
	if !strings.Contains(out.String(), metrics.NoSourcePrefix) {
		t.Error("no NO SOURCE mark in the exposition")
	}
}

// REQ-TRU-001: noema_trust_outcome_total{outcome} counts each DECISION_MADE once, by its outcome.
func TestTrustOutcomeCountsEachDecisionByItsOutcome(t *testing.T) {
	reg, rc := newRC(t)
	rows := []chain.Row{rcDecision(1, "ALLOW"), rcDecision(2, "ALLOW"), rcDecision(3, "REJECT"), rcDecision(4, "ESCALATE"), rcDecision(5, "CLARIFY"),
		rcRow(6, "RECEIPT", `{}`, `{"outcome":"ALLOW"}`)}
	if n, err := rc.Observe("ten_synth01", rows); err != nil || n == 0 {
		t.Fatalf("Observe = %d, %v", n, err)
	}
	for o, want := range map[string]float64{"ALLOW": 2, "REJECT": 1, "ESCALATE": 1, "CLARIFY": 1} {
		if got := rcValue(reg, alerting.MetricTrustOutcome, "outcome", o); got != want {
			t.Errorf("outcome %s = %v, want %v", o, got, want)
		}
	}
}

// INV-21: a row read twice, in the same call or in a later one, is counted once.
func TestARowIsCountedOnce(t *testing.T) {
	reg, rc := newRC(t)
	rows := []chain.Row{rcDecision(1, "ESCALATE"), rcDecision(1, "ESCALATE")}
	_, _ = rc.Observe("ten_synth01", rows)
	_, _ = rc.Observe("ten_synth01", rows)
	if got := rcValue(reg, alerting.MetricHandedToPerson); got != 1 {
		t.Errorf("escalations = %v, want 1", got)
	}
	if got := rcValue(reg, alerting.MetricTrustOutcome, "outcome", "ESCALATE"); got != 1 {
		t.Errorf("trust outcome ESCALATE = %v, want 1", got)
	}
}

// Each event moves only its own counter.
func TestEachEventMovesOnlyItsOwnCounter(t *testing.T) {
	for name, tc := range map[string]struct {
		row  chain.Row
		want string
	}{
		"escalation is a decision that escalates": {rcDecision(1, "ESCALATE"), alerting.MetricHandedToPerson},
		"a clarification request":                 {rcRow(1, "CLARIFICATION_REQUESTED", `{}`, `{"slot":"x"}`), alerting.MetricClarification},
		"a contradiction freeze":                  {rcRow(1, "CONTRADICTION_FREEZE_SET", `{}`, ""), alerting.MetricContradictionFreeze},
		"an injection security event":             {rcRow(1, "SECURITY_EVENT", `{"kind":"INJECTION_DETECTED"}`, ""), alerting.MetricInjectionDetected},
		"a deduplicated input":                    {rcRow(1, "INPUT_DEDUPLICATED", `{}`, ""), alerting.MetricInputDeduplicated},
		"a failed callback":                       {rcRow(1, "CALLBACK_FAILED", `{}`, ""), alerting.MetricCallbackFailures},
		"a verdict of UNKNOWN":                    {rcVerdict(1, "UNKNOWN", "PREDICATE_UNKNOWN"), alerting.MetricUnknownState},
		"a verdict with POSTCONDITION_UNVERIFIED": {rcVerdict(1, "NOT_ACHIEVED", "POSTCONDITION_UNVERIFIED"), alerting.MetricPostconditionUnverified},
	} {
		t.Run(name, func(t *testing.T) {
			reg, rc := newRC(t)
			if n, err := rc.Observe("ten_synth01", []chain.Row{tc.row}); err != nil || n < 1 {
				t.Fatalf("Observe = %d, %v", n, err)
			}
			if got := rcValue(reg, tc.want); got != 1 {
				t.Errorf("%s = %v, want 1", tc.want, got)
			}
			for _, other := range rcNames {
				if other == tc.want || other == alerting.MetricTrustOutcome || other == alerting.MetricGrantVoided {
					continue
				}
				if got := rcValue(reg, other); got > 0 {
					t.Errorf("%s moved to %v on the wrong event", other, got)
				}
			}
		})
	}
}

// Look-alikes count nothing: a SECURITY_EVENT of another kind, a verdict that is ACHIEVED, a decision that allows.
func TestLookAlikesCountNothing(t *testing.T) {
	reg, rc := newRC(t)
	_, _ = rc.Observe("ten_synth01", []chain.Row{
		rcRow(1, "SECURITY_EVENT", `{"kind":"SIGNATURE_INVALID"}`, ""),
		rcVerdict(2, "ACHIEVED", "PREDICATE_TRUE"),
		rcDecision(3, "ALLOW"),
	})
	for _, n := range []string{alerting.MetricInjectionDetected, alerting.MetricUnknownState, alerting.MetricPostconditionUnverified, alerting.MetricHandedToPerson} {
		if got := rcValue(reg, n); got > 0 {
			t.Errorf("%s = %v on a look-alike", n, got)
		}
	}
}

// REQ-OBS-001: noema_grant_voided_total{reason} counts GRANT_VOIDED by the reason in the event body, over the closed set of the Record contract.
func TestGrantVoidedIsCountedByReasonAndEveryRecordReasonIsInTheEnum(t *testing.T) {
	reg, rc := newRC(t)
	reasons := chain.GrantVoidReasonsV4()
	for i, r := range reasons {
		if _, err := rc.Observe("ten_synth01", []chain.Row{rcRow(int64(i+1), "GRANT_VOIDED", `{"reason":"`+r+`"}`, "")}); err != nil {
			t.Fatalf("reason %s: %v", r, err)
		}
	}
	for _, r := range reasons {
		if got := rcValue(reg, alerting.MetricGrantVoided, "reason", r); got != 1 {
			t.Errorf("reason %s = %v, want 1", r, got)
		}
	}
}

// PERD 44.1: a value outside an enum is never passed through. It is not counted under a new series, and the call says that rows could not be judged.
func TestAnUnknownLabelValueIsNeverPassedThrough(t *testing.T) {
	reg, rc := newRC(t)
	_, err := rc.Observe("ten_synth01", []chain.Row{
		rcRow(1, "GRANT_VOIDED", `{"reason":"a free text reason for tenant ten_synth01"}`, ""),
		rcDecision(2, "ALLOW but with a sentence"),
		rcRow(3, "GRANT_VOIDED", `not json`, ""),
	})
	if err == nil {
		t.Error("rows that could not be judged were not reported")
	}
	for _, s := range reg.Samples() {
		if (s.Name == alerting.MetricGrantVoided || s.Name == alerting.MetricTrustOutcome) && s.Value > 0 {
			t.Errorf("%v counted under %v", s.Name, s.Labels)
		}
	}
	if strings.Contains(err.Error(), "ten_synth01") || strings.Contains(err.Error(), "sentence") {
		t.Error("the error carries content (AGENT-13)")
	}
}

// PERD 44.1: labels carry enums only; the exposition carries no identifier and no label is a tenant, a reference or a free text.
func TestTheExpositionCarriesNoIdentifier(t *testing.T) {
	reg, rc := newRC(t)
	rows := []chain.Row{rcDecision(1, "ALLOW"), rcDecision(2, "REJECT"), rcRow(3, "GRANT_VOIDED", `{"reason":"EXPIRED"}`, ""), rcVerdict(4, "UNKNOWN", "POSTCONDITION_UNVERIFIED")}
	rows[0].CorrelationID, rows[0].ObjectRef = "corr_synth01", "dec_synth01"
	_, _ = rc.Observe("ten_synth01", rows)
	if fs := corrcheck.CheckSamples(reg.Samples()); len(fs) != 0 {
		t.Errorf("series carry identity: %v", fs)
	}
	var out strings.Builder
	_ = reg.WriteText(&out)
	for _, bad := range []string{"ten_", "corr_", "dec_", "grt_", "rcp_", "tenant", "synth01"} {
		if strings.Contains(out.String(), bad) {
			t.Errorf("the exposition holds %q", bad)
		}
	}
	for _, s := range reg.Samples() {
		for k := range s.Labels {
			if k != "outcome" && k != "reason" {
				t.Errorf("label %q is not one of the two enum labels", k)
			}
		}
	}
}

// A tenant is never a label, but each tenant is read on its own cursor: one tenant's rows do not hide another's.
func TestEachTenantHasItsOwnCursor(t *testing.T) {
	reg, rc := newRC(t)
	_, _ = rc.Observe("ten_synth01", []chain.Row{rcDecision(1, "ESCALATE"), rcDecision(2, "ESCALATE")})
	_, _ = rc.Observe("ten_synth02", []chain.Row{rcDecision(1, "ESCALATE")})
	if got := rcValue(reg, alerting.MetricHandedToPerson); got != 3 {
		t.Errorf("escalations = %v, want 3", got)
	}
	if _, err := rc.Observe("", nil); err == nil {
		t.Error("an empty tenant was accepted")
	}
}
