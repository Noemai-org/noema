package trustport

// BEN-39 release 2 (the prompt of 24 Dec 2026: "A handoff never counts against a rate"; REQ-TRU-012, REQ-TRU-010; A1675, A503; SYNTHETIC): the grant of an escalation
// action, a decision that names its ESCALATE disposition, is the handoff's. The grant-issue transaction neither limits it nor counts it: two handoffs of one agent are
// both issued while the agent is at a rate of one, the count of the rate leaves them out, and the agent's own second write is still refused. The test uses testpg and runs in CI.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestAHandoffGrantIsNeitherLimitedNorCounted(t *testing.T) {
	w := newRecWorldLimits(t, recorder.NewEscalationSet(recCap), rateLimitsStub{limit: 1, declared: true})
	if res, err := w.a.Record(recCtx(t), agentRateRequest(t, 0)); err != nil || len(res.GrantIDs) != 1 {
		t.Fatalf("the agent's own first write at a rate of one: %+v, %v; want its grant", res, err)
	}
	disposition := w.action(t, 1).DispositionDecisionID
	for i := 1; i <= 2; i++ {
		h := agentRateRequest(t, i)
		h.DispositionDecisionID = disposition
		if res, err := w.a.Record(recCtx(t), h); err != nil || len(res.GrantIDs) != 1 {
			t.Fatalf("handoff %d with the agent at its rate: %+v, %v; want its grant (a handoff never counts against a rate)", i, res, err)
		}
	}
	var counted int
	if err := w.trust.QueryRow(recCtx(t), grantCountSQL, recTenant, agentRateRequest(t, 0).PrincipalID, recCap).Scan(&counted); err != nil || counted != 1 {
		t.Fatalf("the rate count after one own write and two handoffs: %d, %v; want 1 (the handoffs' grants are not counted)", counted, err)
	}
	if _, err := w.a.Record(recCtx(t), agentRateRequest(t, 3)); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("the agent's own second write at a rate of one: %v; want ErrRateLimited", err)
	}
}
