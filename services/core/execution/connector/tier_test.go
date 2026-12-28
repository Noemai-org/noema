package connector_test

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
)

// EXE-15 (REQ-EXE-010, REQ-OPS-006; INV-33, INV-34, INV-03; SYNTHETIC): the tier gate. A write dispatches only when the connector's current qualification places the command at the tier the decision
// needs. A shortfall is a CONFIRM or a hand-off, never a write; an expired or missing qualification is a shortfall; tier C never dispatches.

var now = time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

func q(t connector.Tier, valid bool) *connector.Qualification {
	exp := now.Add(time.Hour)
	if !valid {
		exp = now.Add(-time.Second)
	}
	return &connector.Qualification{Tier: t, ExpiresAt: exp}
}

func TestTheGateAnswersEveryNeedAndTier(t *testing.T) { // REQ-EXE-010
	cases := []struct {
		name string
		need connector.Need
		q    *connector.Qualification
		want connector.Verdict
	}{
		{"tier A, autonomous write: dispatch", connector.NeedAutonomous, q(connector.TierA, true), connector.Verdict{Action: connector.ActionDispatch}},
		{"tier A, approved write: dispatch", connector.NeedApproved, q(connector.TierA, true), connector.Verdict{Action: connector.ActionDispatch}},
		{"tier B, approved write: dispatch", connector.NeedApproved, q(connector.TierB, true), connector.Verdict{Action: connector.ActionDispatch}},
		{"tier B, autonomous write: not a write, a CONFIRM", connector.NeedAutonomous, q(connector.TierB, true), connector.Verdict{Action: connector.ActionConfirm, Reason: connector.ReasonTierBelow}},
		{"tier C, autonomous write: a work order", connector.NeedAutonomous, q(connector.TierC, true), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}},
		{"tier C, approved write: still a work order", connector.NeedApproved, q(connector.TierC, true), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonTierC}},
		{"no qualification: a work order, no write", connector.NeedAutonomous, nil, connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonMissing}},
		{"expired tier A: a work order, no write", connector.NeedAutonomous, q(connector.TierA, false), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonExpired}},
		{"a tier the gate does not know: a work order", connector.NeedAutonomous, &connector.Qualification{Tier: "D", ExpiresAt: now.Add(time.Hour)}, connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonUnknownTier}},
		{"a need the gate does not know: a work order", connector.Need("SOMETIMES"), q(connector.TierA, true), connector.Verdict{Action: connector.ActionWorkOrder, Reason: connector.ReasonUnknownNeed}},
	}
	for _, c := range cases {
		if got := connector.Gate(c.need, c.q, now); got != c.want {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestAQualificationExpiringAtThisInstantIsExpired(t *testing.T) { // REQ-EXE-010: an expired qualification is a shortfall; the boundary fails closed
	got := connector.Gate(connector.NeedAutonomous, &connector.Qualification{Tier: connector.TierA, ExpiresAt: now}, now)
	if got.Action == connector.ActionDispatch {
		t.Fatalf("dispatched on a qualification that expires now: %+v", got)
	}
}

func TestNoShortfallEverDispatches(t *testing.T) { // REQ-EXE-010, INV-03
	for _, need := range []connector.Need{connector.NeedAutonomous, connector.NeedApproved, "x"} {
		for _, tier := range []connector.Tier{connector.TierA, connector.TierB, connector.TierC, "D", ""} {
			for _, valid := range []bool{true, false} {
				v := connector.Gate(need, q(tier, valid), now)
				if v.Action == connector.ActionDispatch && v.Reason != connector.ReasonNone {
					t.Errorf("a dispatch that names a reason: %v %v %v -> %+v", need, tier, valid, v)
				}
				if v.Action != connector.ActionDispatch && v.Reason == connector.ReasonNone {
					t.Errorf("a refusal with no reason: %v %v %v -> %+v", need, tier, valid, v)
				}
			}
		}
	}
}
