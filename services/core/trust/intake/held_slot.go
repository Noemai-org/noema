package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// EffectSlots says whether the effect slot of a write is already held (EXE-05; REQ-EXE-009, REQ-RCV-001, INV-31, INV-37, AGENT-08): an earlier write of the same slot was sent, or took effect, and
// Execution would refuse the grant of a new one. Trust asks before it allows a write, so that it never gives a grant that cannot be spent. The composition supplies the adapter; it reads and never
// changes a slot. A capability with no slot is never held. An error is never "not held".
type EffectSlots interface {
	Held(ctx context.Context, tenantID, capabilityID, targetRef string) (bool, error)
}

// heldSlot is the last question of T12 for a write: is the slot of any step of the plan held. A held slot goes to a person, for the reason of an unverified write: the evidence asks for the write while
// an earlier one may stand. PERD 30.2 also has a retry of a write that verifiably did not happen; it needs the slot released first, and no grant can do that yet (status/EXE-05.md,
// the CONFLICT block), so the safer row applies to it too (AGENT-20). A plan that is not valid is T14's to refuse.
func (e *evaluation) heldSlot(ctx context.Context, r decide.ResolvedIntent) decide.StepResult {
	if e.svc.Slots == nil || !e.late.needsWrite || e.intent == nil {
		return decide.Continue()
	}
	p, ok, err := e.validPlan(ctx)
	if err != nil {
		return decide.FailStep(err)
	}
	if !ok {
		return decide.Continue()
	}
	for _, s := range p.Steps {
		held, err := e.svc.Slots.Held(ctx, e.req.Session.TenantID, s.CapabilityID, s.TargetRef)
		if err != nil {
			return decide.FailStep(err)
		}
		if held {
			return e.handOver(r, reasonUnverifiedWrite)
		}
	}
	return decide.Continue()
}
