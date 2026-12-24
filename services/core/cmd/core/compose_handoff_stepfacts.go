package main

import (
	"slices"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// deliverySteps puts the facts of a handoff's delivery in front of a step source (EXE-18; REQ-TRU-010, REQ-RES-002; INV-14, INV-20). packOf gives the bytes of the pack that declares the capability for the
// tenant. A pack that cannot be found or read refuses the step.
func deliverySteps(inner trustport.StepFactSource, packOf func(tenant, capability string) ([]byte, error)) trustport.StepFactSource {
	return trustport.HandoffStepFacts{Inner: inner, Delivers: func(tenant, capability string) (bool, error) {
		raw, err := packOf(tenant, capability)
		if err != nil {
			return false, err
		}
		h, err := packdoc.HandoffOf(raw)
		if err != nil {
			return false, err
		}
		return slices.Contains(h.Deliveries(), capability), nil
	}}
}
