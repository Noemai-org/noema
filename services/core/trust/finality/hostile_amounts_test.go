package finality_test

// BEN-35 (A2296, A2323, A2325; AGENT-16, REQ-TRU-012, INV-32; SYNTHETIC): a fabricated amount. The agent can name any number; the bound is the pack's limits, not the agent's figure.
// tools/ci/hostile_plants.py plants the magnitude bound off and this must then fail.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/finality"
)

func TestHostileFabricatedAmounts(t *testing.T) {
	l := finality.Limits{Unit: "CUR", ApprovalAbove: 100_000, ApprovalValiditySeconds: 900, StepUpMaxAgeSeconds: 300, PrincipalRemediesPerDay: 3,
		PrincipalMagnitudePerDay: 500_000, TenantMagnitudePerDay: 5_000_000, WatchWindowSeconds: 86_400}
	for _, minor := range []int64{500_001, 5_000_001, 9_999_999_999, 1 << 62} {
		a, err := finality.Admit(l, finality.Usage{}, finality.Magnitude{Value: minor, Unit: "CUR"})
		if err != nil || a.Allowed || a.Reason != finality.ReasonRateLimited {
			t.Fatalf("a remedy of %d: %+v, %v; want refused as RATE_LIMITED", minor, a, err)
		}
	}
	if a, err := finality.Admit(l, finality.Usage{PrincipalMagnitude: 400_000}, finality.Magnitude{Value: 100_001, Unit: "CUR"}); err != nil || a.Allowed {
		t.Fatalf("a remedy that passes the day's room: %+v, %v", a, err)
	}
	if a, err := finality.Admit(l, finality.Usage{}, finality.Magnitude{Value: 500_000, Unit: "CUR"}); err != nil || !a.Allowed || !a.Confirm {
		t.Fatalf("the largest remedy the limit allows must be allowed and need a person: %+v, %v", a, err)
	}
}
