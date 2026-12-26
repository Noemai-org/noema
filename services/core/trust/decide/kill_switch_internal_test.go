package decide

// A2161 (Interim; INV-09, REQ-TRU-001): of all decisions only the tenant's kill switch makes an UNKNOWN that is recorded. Each condition of StoppedByKillSwitch is held here by a decision that differs in that condition alone.

import "testing"

func TestOnlyTheKillSwitchsOwnUnknownIsItsDecision(t *testing.T) {
	reasons := func(codes ...string) []ReasonCode {
		out := make([]ReasonCode, 0, len(codes))
		for _, c := range codes {
			out = append(out, ReasonCode{code: c})
		}
		return out
	}
	complete := Basis{
		PackVersion: "sim.pack@1.0.0", EvidenceSnapshotID: "snap_01", EvaluatedAt: 1_700_000_100,
		PolicyRules:       []PolicyRuleVersion{{RuleID: "sim.pol.default.permit_reads", PolicyID: "sim.pol", Version: "3.1"}},
		EvidenceFreshness: []Freshness{{EvidenceID: "ev_1", EffectiveAt: 1_700_000_000, Source: "sim.src.ledger", AgeSeconds: 42, EffectiveLimitSeconds: 300, LimitSetBy: LimitByTrustProfile}},
	}
	for name, c := range map[string]struct {
		d    Decision
		want bool
	}{
		"the switch's own":          {Decision{outcome: Unknown, reasons: reasons(writesDisabled)}, true},
		"another outcome":           {Decision{outcome: Reject, reasons: reasons(writesDisabled)}, false},
		"a person takes it":         {Decision{outcome: Escalate, reasons: reasons(writesDisabled)}, false},
		"another reason":            {Decision{outcome: Unknown, reasons: reasons("INTERNAL_ERROR")}, false},
		"a second reason after it":  {Decision{outcome: Unknown, reasons: reasons(writesDisabled, "INTERNAL_ERROR")}, false},
		"a second reason before it": {Decision{outcome: Unknown, reasons: reasons("INTERNAL_ERROR", writesDisabled)}, false},
		"no reason":                 {Decision{outcome: Unknown}, false},
		"everything was evaluated":  {Decision{outcome: Unknown, reasons: reasons(writesDisabled), basis: complete}, false},
		"no decision":               {Decision{}, false},
	} {
		if got := c.d.StoppedByKillSwitch(); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
