package recorder

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

// HandoffSetting names one version of the tenant's choice of where its handoffs go (TRU-25). CapabilityID is the setting's own: empty for the tenant's default.
type HandoffSetting struct {
	CapabilityID string
	Version      int64
}

// HandoffSettings answers which setting is in force for a capability, in the transaction that writes the decision, so the answer is the login's own tenant's (INV-12). found is false when the tenant has chosen no
// destination; a setting that cannot be read is an error, never "none".
type HandoffSettings interface {
	InForce(ctx context.Context, tx pgx.Tx, capabilityID string) (s HandoffSetting, found bool, err error)
}

// HandoffModes answers which operating mode is in force for a capability, in the transaction that writes the decision (REQ-TRU-017; A1855). A mode that cannot be read is an error, never a guess.
type HandoffModes interface {
	ModeInForce(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, error)
}

// checkHandoff holds the shape of HandoffStepOf before anything is written: only an ESCALATE names it, and in the shape of a decision ID.
func checkHandoff(r Request) error {
	if r.HandoffStepOf != "" && (r.Decision.Outcome() != decide.Escalate || r.DispositionDecisionID != "" || !decisionRe.MatchString(r.HandoffStepOf)) {
		return fmt.Errorf("%w: only an ESCALATE reached on a step of a handoff names that handoff's decision", ErrRequest)
	}
	return nil
}

// bindHandoff adds to the DECISION_MADE payload of an ESCALATE what makes it a handoff that can be delivered or not (REQ-TRU-010; A1855, A1867, A1879). An ESCALATE of its own names the mode in force for the
// capability it is about, when it names one, so that nothing is sent for a matter in SHADOW, and the setting in force, when there is one: a send is bound to that version, so a later change of the setting moves nothing already decided. An ESCALATE reached on a step of a handoff is no handoff: it names the disposition it follows, which Write
// has checked is an ESCALATE of the same tenant and intent, and carries no setting.
func (w *Writer) bindHandoff(ctx context.Context, tx pgx.Tx, r Request, payload map[string]any) error {
	if r.Decision.Outcome() != decide.Escalate {
		return nil
	}
	if r.HandoffStepOf != "" {
		payload["disposition_decision_id"] = r.HandoffStepOf
		return nil
	}
	if w.HandoffModes != nil && r.HandoffCapabilityID != "" {
		m, err := w.HandoffModes.ModeInForce(ctx, tx, r.TenantID, r.HandoffCapabilityID)
		if err != nil {
			return fmt.Errorf("%sread the mode of the handoff: %w", errPrefix, err)
		}
		payload["mode"] = m.String()
	}
	if w.Handoffs == nil {
		return nil
	}
	s, found, err := w.Handoffs.InForce(ctx, tx, r.HandoffCapabilityID)
	switch {
	case err != nil:
		return fmt.Errorf("%sread the handoff setting: %w", errPrefix, err)
	case !found:
		return nil
	case s.Version < 1:
		return errors.New(errPrefix + "the handoff setting names no version")
	}
	payload["handoff_setting"] = map[string]any{"capability_id": s.CapabilityID, "config_version": s.Version}
	return nil
}
