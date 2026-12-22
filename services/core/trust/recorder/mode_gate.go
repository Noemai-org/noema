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

// authorizeSteps asks the gate for each step, in order, and returns the bindings in step order. A refusal wraps ErrModeRefused; any other error is a fault.
func (w *Writer) authorizeSteps(ctx context.Context, tx pgx.Tx, r Request) ([]modes.Binding, error) {
	out := make([]modes.Binding, 0, len(r.Steps))
	for i, s := range r.Steps {
		b, err := w.Modes.Authorize(ctx, tx, ModeStep{TenantID: r.TenantID, CapabilityID: s.CapabilityID, ConfirmationEventID: r.ConfirmationEventID})
		switch {
		case errors.Is(err, modes.ErrRefused):
			return nil, fmt.Errorf("%w: %w", ErrModeRefused, err)
		case err != nil:
			return nil, fmt.Errorf("%smode gate, step %d: %w", errPrefix, i, err)
		}
		out = append(out, b)
	}
	return out, nil
}
