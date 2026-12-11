package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/predicate"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/reconcile/mapping"
)

// compose_packroute_reads.go: the reads a capability needs, each against the pack of the tenant's set that declares it (TRU-19, A1161; REQ-TRU-016, REQ-TRU-012, REQ-CAP-006, REQ-EXE-009;
// INV-12, INV-14, INV-16, INV-37; AGENT-13). Each one asks the router with the tenant and the capability, so a capability is never read against another pack and a tenant is never read
// against a pack it is not bound to. A route that is unknown or whose pack cannot answer is an error: no read falls back to another pack (fail closed). No error names a tenant, a
// capability or a ref.

// StepParamsOf is the plan params the capability's outcome binding discloses, from the outcome bindings of the pack that declares the capability (A774). A capability with no binding
// has none.
func (r *packRouter) StepParamsOf(tenant, capability string) (map[string]controller.ParamHandling, error) {
	rp, err := r.PackOfCapability(tenant, capability)
	if err != nil {
		return nil, err
	}
	policy, err := stepParamPolicyFromPack(rp.Raw)
	if err != nil {
		return nil, err
	}
	return policy.Bound(capability)
}

// EvidenceScopeOf is the scope of the evidence entities the capability is read against: the evidence descriptors of the pack that declares it.
func (r *packRouter) EvidenceScopeOf(tenant, capability string) (predicate.Scope, error) {
	rp, err := r.PackOfCapability(tenant, capability)
	if err != nil {
		return predicate.Scope{}, err
	}
	return mapping.ScopeFromDescriptors(rp.Raw)
}

// RateOf is the rate limit the capability's descriptor declares, from the trustpack.Pack of the pack that declares it. A pack trustpack cannot decode gives errPackRouteNoTrustPack, never
// another pack's answer.
func (r *packRouter) RateOf(tenant, capability string) (limit int, declared bool, err error) {
	rp, err := r.PackOfCapability(tenant, capability)
	if err != nil {
		return 0, false, err
	}
	p, err := rp.TrustPack()
	if err != nil {
		return 0, false, err
	}
	limit, declared = p.RatePerPrincipalPerHour(capability)
	return limit, declared, nil
}

// routedSlotSteps is the StepFactSource that adds the slot of a governed step to the facts its inner source gives, reading the slot family from the pack of the snapshot's tenant that
// declares the step's capability. The routing comes first: a step of a capability no pack of the tenant's set declares is refused before the inner source is asked.
type routedSlotSteps struct {
	Inner  trustport.StepFactSource
	Router *packRouter
}

var _ trustport.StepFactSource = routedSlotSteps{}

func (s routedSlotSteps) StepFacts(ctx context.Context, snap trustport.SealedSnapshot, st intake.RecordStep) (trustport.RecordStepFacts, error) {
	rp, err := s.Router.PackOfCapability(snap.TenantID, st.CapabilityID)
	if err != nil {
		return trustport.RecordStepFacts{}, err
	}
	families, err := slotFamilies(rp.Raw)
	if err != nil {
		return trustport.RecordStepFacts{}, err
	}
	f, err := s.Inner.StepFacts(ctx, snap, st)
	if err != nil {
		return trustport.RecordStepFacts{}, err
	}
	if family, ok := families[st.CapabilityID]; ok {
		f.Slot = &trustport.SlotFacts{Family: family, Epoch: firstSlotEpoch}
	}
	return f, nil
}
