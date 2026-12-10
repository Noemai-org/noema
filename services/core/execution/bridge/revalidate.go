package bridge

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/ports"
)

// Revalidator is E7 over a connector's reads (A1052, A1071 D5): it resolves the capability of the plan step to its archetype through the pack's Bindings and asks the TargetRecordReader to re-read,
// fresh, exactly what the capability's descriptor names and to compare it with what the grant was issued against. Any read that cannot be made is an error, which the controller turns into
// a void grant (REVALIDATION_UNAVAILABLE); an unreadable answer is never a pass. A capability the pack did not bind has no revalidation, so its grant is void too. The Revalidator names no
// capability id and no fact (INV-14).
type Revalidator struct {
	Bindings ports.Bindings
	Reader   ports.TargetRecordReader
}

var _ controller.Revalidator = Revalidator{}

// Revalidate implements controller.Revalidator.
func (r Revalidator) Revalidate(ctx context.Context, g controller.Grant, step controller.PlanStep) (controller.Revalidation, error) {
	arch, ok := r.Bindings.ArchetypeOf(step.CapabilityID)
	if !ok || r.Reader == nil {
		return controller.Revalidation{}, fmt.Errorf("bridge: no revalidation for capability %q", step.CapabilityID)
	}
	tokens := make([]string, 0, len(g.TargetVersions))
	for _, v := range g.TargetVersions {
		tokens = append(tokens, v.VersionToken)
	}
	res, err := r.Reader.Revalidate(ctx, ports.RevalidationRequest{Archetype: arch, TenantID: g.TenantID, PrincipalID: g.PrincipalID, TargetRef: g.TargetRef,
		ExpectedVersionTokens: tokens, Params: step.Params})
	if err != nil {
		return controller.Revalidation{}, err
	}
	return controller.Revalidation{Passed: res.Passed, ChangedFacts: res.ChangedFacts}, nil
}
