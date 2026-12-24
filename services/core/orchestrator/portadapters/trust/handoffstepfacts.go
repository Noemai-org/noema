package trustport

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile"
)

// HandoffStepFacts is the StepFactSource in front of another one (EXE-18; REQ-TRU-010, REQ-RES-002; INV-17, INV-20; A1853). A step that delivers a handoff does not touch the target it is about: what it
// writes is the message at the destination, whose state Execution reads again before the send. So its grant names no version of the target, and it stands when the target is frozen, its evidence is
// missing or its facts disagree: that is when a handoff is needed. Every other step is answered by Inner, unchanged. That a delivery follows a recorded ESCALATE is not judged here: the intake asks the Record
// before the gates and the Recorder writes no delivery without it.
type HandoffStepFacts struct {
	Inner StepFactSource
	// Delivers answers whether the capability is the delivery of a handoff that a pack of the tenant declares. An error refuses the step.
	Delivers func(tenantID, capabilityID string) (bool, error)
}

var _ StepFactSource = HandoffStepFacts{}

// StepFacts implements StepFactSource.
func (s HandoffStepFacts) StepFacts(ctx context.Context, snap SealedSnapshot, st intake.RecordStep) (RecordStepFacts, error) {
	if s.Inner == nil || s.Delivers == nil {
		return RecordStepFacts{}, ErrConfig
	}
	delivers, err := s.Delivers(snap.TenantID, st.CapabilityID)
	if err != nil {
		return RecordStepFacts{}, wrapped(ErrStepPermission, err)
	}
	if !delivers {
		return s.Inner.StepFacts(ctx, snap, st)
	}
	if snap.TenantID == "" || !targetRefRe.MatchString(st.TargetRef) {
		return RecordStepFacts{}, wrapped(ErrStepVersion, ErrStepTargetRef)
	}
	perm, err := reconcile.NewFreezeGate([]string{st.CapabilityID}).PermitTarget(true, st.CapabilityID, st.TargetRef)
	if err != nil {
		return RecordStepFacts{}, wrapped(ErrStepPermission, err)
	}
	return RecordStepFacts{Permission: perm}, nil
}
