package main

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/platform/resourceref"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_plansource_handoff.go is the plan step of a handoff's delivery (EXE-18; REQ-EXE-001, REQ-EXE-010, REQ-TRU-010; INV-03, INV-12, INV-14; A1867, A1883, A1900). It differs from every other
// step in three things: the connector is the one of the tenant's setting the handoff was bound to, never the pack's; the key is one handoff per subject and reason, and per investigation where the
// destination has no status; and the step says that it is a handoff, which asks the tier gate for the signed handoff qualification and grants nothing.

// handoffPins is what the decision of a delivery is bound to: the handoff it follows, the connector of the setting version the handoff was bound to, and the investigation (empty when it is not one).
type handoffPins struct{ HandoffRef, ConnectorID, InvestigationID string }

// handoffPinsReader reads the pins on the tenant's own Execution login. A decision that is no step of a handoff, a handoff made in SHADOW, and a setting that names no connector or has been changed
// since are errNoHandoffStep: nothing is sent.
type handoffPinsReader interface {
	HandoffStep(ctx context.Context, tenantID, decisionID string) (handoffPins, error)
}

var errNoHandoffStep = errors.New("cmd/core: the decision is not a step of a handoff that goes to a connector now")

// HandoffStep implements handoffPinsReader.
func (s storePlanInputs) HandoffStep(ctx context.Context, tenantID, decisionID string) (handoffPins, error) {
	return handoffPins{}, ErrPlanInputs
}

// handoffPlans is the handoff the source's pack declares and the reader of a delivery's pins.
type handoffPlans struct {
	Declared *packdoc.Handoff
	Pins     handoffPinsReader
}

func (h handoffPlans) delivers(capabilityID string) bool {
	return slices.Contains(h.Declared.Deliveries(), capabilityID)
}

// step gives a delivery its connector and the fields of its key. The handoff the plan names must be the one the decision follows. Everything it does not hold refuses the step.
func (h handoffPlans) step(ctx context.Context, g controller.Grant, in planInputs, facts *planStepFacts) (controller.KeyFields, error) {
	var none controller.KeyFields
	if facts.Governed != nil || facts.ConnectorCommand != connector.HandoffCommand {
		return none, refusePlan("the capability delivers a handoff and its binding is not the handoff command alone")
	}
	if absent(h.Pins) {
		return none, refusePlan("the handoff's own setting cannot be read")
	}
	pins, err := h.Pins.HandoffStep(ctx, g.TenantID, g.DecisionID)
	switch {
	case errors.Is(err, errNoHandoffStep):
		return none, refusePlan("the decision is not a step of a handoff that goes to a connector now")
	case err != nil:
		return none, err
	case pins.HandoffRef == "" || in.Facts[intake.HandoffRefFact] != pins.HandoffRef:
		return none, refusePlan("the plan's handoff is not the one the decision follows")
	case pins.ConnectorID == "":
		return none, refusePlan("the handoff's setting names no connector")
	}
	_, _, subject, err := resourceref.Parse(in.SubjectRef)
	if err != nil {
		return none, refusePlan("the key's subject: the admitted intent holds no resolved subject reference")
	}
	reason := in.Facts[intake.HandoffReasonFact]
	if strings.TrimSpace(reason) == "" {
		return none, refusePlan("the key's reason code: the handoff holds no reason")
	}
	if in.PolicyID == "" {
		return none, refusePlan("the decision names no policy id, so the key has no policy scope")
	}
	epoch, err := h.Declared.EpochField(in.LogicalResolutionEpoch, pins.InvestigationID)
	if err != nil {
		return none, refusePlan("the key's last field: %v", err)
	}
	facts.ConnectorRef = pins.ConnectorID
	return controller.KeyFields{SubjectRef: subject, LogicalAction: g.CapabilityID, ReasonCode: reason, PolicyScope: in.PolicyID, LogicalResolutionEpoch: epoch}, nil
}
