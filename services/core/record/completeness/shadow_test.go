package completeness_test

// TRU-RELEASE-2b (A2026; REQ-AUD-002, REQ-TRU-017; INV-10; SoT v1.18 §39): a SHADOW decision records the decision Trust would have made and nothing else, so an ALLOW with SHADOW in force and no write event
// is not a governed write that lost its events. The exemption is exactly that: any write event in the correlation makes it governed whatever its decision says, and a mode that is not SHADOW, or a payload that cannot be
// read, stays consequential. SYNTHETIC rows.

import (
	"fmt"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/record/completeness"
)

func modeDecision(corr, outcome, mode string) chain.Row {
	p := fmt.Sprintf(`{"decision_outcome":%q,"write_needed":true,"mode":%q}`, outcome, mode)
	return chain.Row{Seq: 1, CorrelationID: corr, EventType: "DECISION_MADE", EventID: "recev_m_" + corr, Payload: &p}
}

func TestAShadowAllowWithNoWriteEventIsNotAGovernedWriteThatLostItsEvents(t *testing.T) {
	rep := completeness.Check([]chain.Row{modeDecision("corr_s", "ALLOW", "SHADOW")}, nil)
	if !rep.Complete() || rep.Governed != 0 || rep.Checked != 1 {
		t.Fatalf("%+v", rep)
	}
}

func TestOnlyShadowIsExemptAndNothingElseSaysSo(t *testing.T) {
	for _, mode := range []string{"ASSISTED", "GOVERNED", "OFF", "shadow", "SHADOW ", ""} {
		rep := completeness.Check([]chain.Row{modeDecision("corr_a", "ALLOW", mode)}, nil)
		if rep.Complete() || rep.Governed != 1 {
			t.Errorf("mode %q: %+v, want a governed write with events missing", mode, rep)
		}
	}
	for name, payload := range map[string]string{"a mode that is a number": `{"decision_outcome":"ALLOW","mode":3}`, "a mode that is an object": `{"decision_outcome":"ALLOW","mode":{"x":"SHADOW"}}`,
		"an outcome that is damaged and shadow": `{"decision_outcome":"???","mode":"SHADOW"}`} {
		p := payload
		rep := completeness.Check([]chain.Row{{Seq: 1, CorrelationID: "corr_x", EventType: "DECISION_MADE", EventID: "recev_x", Payload: &p}}, nil)
		if rep.Complete() {
			t.Errorf("%s: treated as complete", name)
		}
	}
}

// A decision that says SHADOW cannot hide a write: any write event of the correlation makes it governed, and then its events are required.
func TestAShadowDecisionBesideAWriteEventIsStillAGovernedWrite(t *testing.T) {
	for _, ty := range []string{"GRANT_ISSUED", "GRANT_SPENT", "DISPATCH_ATTEMPTED", "RECEIPT", "REVALIDATION_PASSED"} {
		rs := []chain.Row{modeDecision("corr_w", "ALLOW", "SHADOW"), {Seq: 2, CorrelationID: "corr_w", EventType: ty, EventID: "recev_w"}}
		rep := completeness.Check(rs, nil)
		if rep.Complete() || rep.Governed != 1 {
			t.Errorf("%s: %+v", ty, rep)
		}
	}
}

// TRU-RELEASE-2c, A2137: a SHADOW case that ends in SHADOWED is complete: the decision it would have made (ALLOW or CONFIRM, mode SHADOW) and the recorded end, with no grant, no dispatch and no
// explanation, are everything the Record owes it. A write event beside the shadow end still makes it a governed write that is not complete.
func TestAShadowCaseThatEndedInShadowedIsComplete(t *testing.T) {
	for _, outcome := range []string{"ALLOW", "CONFIRM"} {
		end := `{"investigation_id":"inv_AA11","from":"EVALUATING","to":"SHADOWED","from_version":2,"to_version":3}`
		rows := []chain.Row{modeDecision("corr_s", outcome, "SHADOW"), {Seq: 2, CorrelationID: "corr_s", EventType: "INVESTIGATION_STATE_CHANGED", EventID: "recev_end", Payload: &end}}
		if rep := completeness.Check(rows, nil); !rep.Complete() || rep.Governed != 0 {
			t.Errorf("%s: %+v", outcome, rep)
		}
	}
	end := `{"to":"SHADOWED"}`
	rows := []chain.Row{modeDecision("corr_w", "ALLOW", "SHADOW"), {Seq: 2, CorrelationID: "corr_w", EventType: "INVESTIGATION_STATE_CHANGED", EventID: "recev_end", Payload: &end},
		{Seq: 3, CorrelationID: "corr_w", EventType: "DISPATCH_ATTEMPTED", EventID: "recev_d"}}
	if rep := completeness.Check(rows, nil); rep.Complete() || rep.Governed != 1 {
		t.Errorf("a shadow end beside a dispatch: %+v", rep)
	}
}
