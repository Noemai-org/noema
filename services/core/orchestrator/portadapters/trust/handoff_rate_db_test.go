package trustport

// BEN-39 release 2 (the prompt of 24 Dec 2026: "A handoff never counts against a rate"; REQ-TRU-012, REQ-TRU-010; A1675, A503; SYNTHETIC): the grant of an escalation
// action, a decision that names its ESCALATE disposition, is the handoff's. A capability in the escalation set is granted only that way (the recorder refuses one that
// names no disposition), so every grant of it is a handoff. The grant-issue transaction neither limits nor counts them: two handoffs of one agent are both issued at a
// rate of one, and the rate's count leaves both out. The agent's own writes stay limited (recorder_rate_db_test.go). The test uses testpg.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/recorder"
)

func TestAHandoffGrantIsNeitherLimitedNorCounted(t *testing.T) {
	w := newRecWorldLimits(t, recorder.NewEscalationSet(recCap), rateLimitsStub{limit: 1, declared: true})
	disposition := w.action(t, 1).DispositionDecisionID
	for i := 1; i <= 2; i++ {
		h := agentRateRequest(t, i)
		h.DispositionDecisionID = disposition
		if res, err := w.a.Record(recCtx(t), h); err != nil || len(res.GrantIDs) != 1 {
			t.Fatalf("handoff %d of an agent at a rate of one: %+v, %v; want its grant (a handoff never counts against a rate)", i, res, err)
		}
	}
	var counted int
	if err := w.trust.QueryRow(recCtx(t), grantCountSQL, recTenant, agentRateRequest(t, 0).PrincipalID, recCap).Scan(&counted); err != nil || counted != 0 {
		t.Fatalf("the rate's count after two handoffs: %d, %v; want 0 (a handoff's grant is not counted)", counted, err)
	}
}
