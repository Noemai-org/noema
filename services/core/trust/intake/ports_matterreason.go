package intake

import (
	"context"
	"maps"
)

// The reason in the key of a logged reference (A2158, OD-P-313; PERD 27.2; REQ-EXE-005, INV-02, INV-12, INV-19). A write that logs a reference on an open matter takes no reason of its own: the reason
// is the matter's, read from its own record in the sealed evidence of the decision. Trust stores it with the inputs of the plan, and Execution puts it in the key. No requester, message, model or
// constant gives one.

// MatterReasonFact is the name the reason has among the facts of a plan. It is Trust's alone: a value of that name from any other place is dropped.
const MatterReasonFact = "matter_reason"

// MatterReasonQuery asks for the reason of the matter one step acts on, in the sealed snapshot the evaluation reads. Facts are the step's own, which name the matter.
type MatterReasonQuery struct {
	TenantID, SnapshotID, CapabilityID string
	Facts                              map[string]string
}

// MatterReasons reads the reason of a matter from its own record in a sealed snapshot. The answer is empty for a capability whose key takes no reason from a matter. For one that does, a matter that is
// not in the snapshot, one with no reason, and evidence that cannot be read are errors: never an empty answer and never a guess.
type MatterReasons interface {
	MatterReason(ctx context.Context, q MatterReasonQuery) (string, error)
}

// readMatterReason keeps the reason of the matter a continuation acts on. A first evaluation acts on none, and a service with no port keeps none: Execution then refuses the write.
func (e *evaluation) readMatterReason(ctx context.Context) error {
	if e.step == nil || e.svc.MatterReasons == nil || e.intent == nil {
		return nil
	}
	reason, err := e.svc.MatterReasons.MatterReason(ctx, MatterReasonQuery{TenantID: e.intent.TenantID, SnapshotID: e.snapshotID, CapabilityID: e.step.capabilityID, Facts: maps.Clone(e.step.facts)})
	if err != nil {
		return err
	}
	e.matterReason = reason
	return nil
}

// withMatterReason sets the matter's reason on a copy of the facts, or removes a fact of that name when Trust read none.
func withMatterReason(in map[string]string, reason string) map[string]string {
	out := cloneStrings(in)
	delete(out, MatterReasonFact)
	if reason == "" {
		return out
	}
	if out == nil {
		out = map[string]string{}
	}
	out[MatterReasonFact] = reason
	return out
}
