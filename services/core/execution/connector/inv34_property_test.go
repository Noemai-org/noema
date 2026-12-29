package connector_test

// TST-03 (REQ-TST-002, PERD 45.2; A2326): INV-34 as a property over the real tier gate. A command is dispatched autonomously only through a current tier-A qualification; with a recorded approval
// it also goes through tier B; tier C, an expired, an unknown or a missing qualification never dispatches. Tier B without an approval asks for one. Data is SYNTHETIC.

import (
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/execution/connector"
)

func TestINV34ACommandRunsAutonomouslyOnlyThroughACurrentTierAQualification(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	// A current tier-C qualification never dispatches, for either need. The draw below reaches that corner in only about three runs in a hundred, so it is also checked on every run.
	for _, need := range []connector.Need{connector.NeedAutonomous, connector.NeedApproved} {
		if v := connector.Gate(need, &connector.Qualification{Tier: connector.TierC, ExpiresAt: now.Add(time.Hour)}, now); v.Action == connector.ActionDispatch {
			t.Fatalf("need %q, a current tier-C qualification: action %s, want no dispatch", need, v.Action)
		}
	}
	rapid.Check(t, func(rt *rapid.T) {
		need := rapid.SampledFrom([]connector.Need{connector.NeedAutonomous, connector.NeedApproved, connector.Need("OTHER")}).Draw(rt, "need")
		var q *connector.Qualification
		if rapid.Bool().Draw(rt, "a qualification") {
			q = &connector.Qualification{Tier: rapid.SampledFrom([]connector.Tier{connector.TierA, connector.TierB, connector.TierC, connector.Tier("Z"), connector.Tier("")}).Draw(rt, "tier"),
				ExpiresAt: now.Add(time.Duration(rapid.IntRange(-3, 3).Draw(rt, "expiry offset hours")) * time.Hour)}
		}
		v := connector.Gate(need, q, now)
		current := q != nil && now.Before(q.ExpiresAt)
		mayDispatch := current && q != nil && (q.Tier == connector.TierA || (q.Tier == connector.TierB && need == connector.NeedApproved)) && (need == connector.NeedAutonomous || need == connector.NeedApproved)
		if (v.Action == connector.ActionDispatch) != mayDispatch {
			rt.Fatalf("need %q qualification %+v: action %s, dispatch allowed=%v", need, q, v.Action, mayDispatch)
		}
		if v.Action == connector.ActionConfirm && !(current && q.Tier == connector.TierB && need == connector.NeedAutonomous) {
			rt.Fatalf("need %q qualification %+v: asked for an approval wrongly", need, q)
		}
	})
}
