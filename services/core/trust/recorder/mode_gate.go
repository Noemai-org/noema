package recorder

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// ErrModeRefused is returned when the mode setting of a capability allows no grant for a step (TRU-21; REQ-TRU-017; SoT v1.18 §39). It wraps the gate's own refusal, so errors.Is(err, ErrModeRefused) and
// modes.CodeOf(err) both answer. Nothing was written. A gate that could not read the setting is a fault of the write and is returned as an error that is not this one.
var ErrModeRefused = errors.New(errPrefix + "the capability's mode allows no grant for this step")

// ModeStep is what the gate is asked about one write step. Every member is Trust's own, from the request the composition built and from the step: ConfirmationEventID is the confirmation the decision spent,
// which the gate reads in the transaction to tell the named approver's approval from the requester's own confirmation of intent.
type ModeStep struct {
	TenantID            string
	CapabilityID        string
	ConfirmationEventID string
}

// ModeGate is the mode check of grant issuance (INV-03, INV-17; REQ-TRU-017). Authorize runs in the caller's transaction, before the first statement that writes, once for each step, and returns the
// binding the step's grant is issued under or a refusal (trust/modes.AuthorizeStep decides). Bind runs in the same transaction after the grant row is inserted and stores the binding of that grant, so no
// grant stands without one. The composition sets it from the same tenant login the Writer's transaction uses.
type ModeGate interface {
	Authorize(ctx context.Context, tx pgx.Tx, s ModeStep) (modes.Binding, error)
	Bind(ctx context.Context, tx pgx.Tx, tenantID, grantID string, b modes.Binding) error
}

// ModeReader is the part of a gate that answers what mode a capability is in without asking for a grant. A gate that has it lets the Writer record the mode of a decision that has no step (a
// CONFIRM) and keep a SHADOW capability from being asked to confirm anything (A2026: SHADOW prompts nobody). It runs on the caller's transaction. configured is false when the capability has no
// setting, which is inactive and has no mode to record. A gate that does not have it records no mode for a decision with no step.
type ModeReader interface {
	Mode(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (mode modes.Mode, configured bool, err error)
}

// stepModes is what the gate said about the steps of one decision: the bindings of the grants to issue, or that the decision is a SHADOW one and issues none, and the mode to record.
type stepModes struct {
	bindings []modes.Binding // one for each step, in step order; nil for a SHADOW decision
	shadow   error           // the first refusal that named SHADOW; nil when no step is in SHADOW
	lowest   modes.Mode      // the lowest mode of the steps: the least authority any step had
	known    bool            // lowest is set
}

// authorizeSteps asks the gate for each step, in order, and returns what it said. A refusal wraps ErrModeRefused; any other error is a fault. A step in SHADOW (modes.IsShadow) is not a failure: the
// decision is recorded as the one Trust would have made and issues no grant (A2026), but only when every other step is allowed or in SHADOW too: a step that is refused for any other reason refuses the
// whole decision, whichever step comes first, so a decision is never part shadow and part issued.
func (w *Writer) authorizeSteps(ctx context.Context, tx pgx.Tx, r Request) (stepModes, error) {
	out := stepModes{bindings: make([]modes.Binding, 0, len(r.Steps)), lowest: modes.Governed}
	for i, s := range r.Steps {
		b, err := w.Modes.Authorize(ctx, tx, ModeStep{TenantID: r.TenantID, CapabilityID: s.CapabilityID, ConfirmationEventID: r.ConfirmationEventID})
		switch {
		case modes.IsShadow(err):
			if out.shadow == nil {
				out.shadow = fmt.Errorf("%w: %w", ErrModeRefused, err)
			}
			out.lowest, out.known = modes.Shadow, true
			continue
		case errors.Is(err, modes.ErrRefused):
			return stepModes{}, fmt.Errorf("%w: %w", ErrModeRefused, err)
		case err != nil:
			return stepModes{}, fmt.Errorf("%smode gate, step %d: %w", errPrefix, i, err)
		}
		out.bindings = append(out.bindings, b)
		out.lowest, out.known = min(out.lowest, b.Effective), true
	}
	if out.shadow != nil {
		out.bindings = nil
	}
	return out, nil
}

// writeModeName is the mode as record-event.v4 DecisionMadePayload names it (mode-config.v1 WriteMode): OFF and READ are both a write mode of OFF.
func writeModeName(m modes.Mode) string {
	switch m {
	case modes.Shadow:
		return "SHADOW"
	case modes.Assisted:
		return "ASSISTED"
	case modes.Governed:
		return "GOVERNED"
	}
	return "OFF"
}
