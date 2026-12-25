package recorder

import (
	"context"
	"errors"
	"fmt"
	"regexp"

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

// HandoffModes answers which operating mode is in force for a capability, in the transaction that writes the decision (REQ-TRU-017; A1855). For no capability (an empty name) it answers for the tenant: ASSISTED when
// one of its capabilities at least is in force at ASSISTED or GOVERNED, else SHADOW, never GOVERNED (A2121). A mode that cannot be read is an error, never a guess.
type HandoffModes interface {
	ModeInForce(ctx context.Context, tx pgx.Tx, tenantID, capabilityID string) (modes.Mode, error)
}

// HandoffUnopenable is a handoff that no operator can open, because its capability was OFF or READ when Trust decided it (REQ-TRU-010; A2121). The matter is on the Record and in the console's list, and does not wait.
// Raised says that the tenant itself was live: then the matter was a person's to take, so an operator must be told.
type HandoffUnopenable struct {
	Mode   modes.Mode
	Raised bool
}

// HandoffMatter is the capability or intent that could not be served and, only for a target the evaluation confirmed, the target with its identifier masked and the sealed evidence the decision read. A member that
// is not known is empty.
type HandoffMatter struct {
	Unresolved      string
	TargetConfirmed bool
	TargetMasked    string
	EvidenceRef     string
}

var (
	unresolvedRe   = regexp.MustCompile(`\A[A-Za-z][A-Za-z0-9_.]{0,127}\z`)
	maskedTargetRe = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[*]{4}[A-Za-z0-9]{1,4}\z`) // at most the last four characters: the Record is not given an unmasked one
	evidenceRefRe  = regexp.MustCompile(`\A[A-Za-z0-9_.:-]{1,64}\z`)
)

// members are the ones that are known, for the DECISION_MADE payload. Whether the target is confirmed is always said; nothing of one that is not can be written (A2044).
func (m HandoffMatter) members() (map[string]any, error) {
	if !m.TargetConfirmed && (m.TargetMasked != "" || m.EvidenceRef != "") {
		return nil, fmt.Errorf("%w: the handoff names a target that was not confirmed", ErrRequest)
	}
	out := map[string]any{"target_confirmed": m.TargetConfirmed}
	for name, v := range map[string]struct {
		value string
		form  *regexp.Regexp
	}{"unresolved": {m.Unresolved, unresolvedRe}, "target_masked": {m.TargetMasked, maskedTargetRe}, "evidence_ref": {m.EvidenceRef, evidenceRefRe}} {
		if v.value == "" {
			continue
		}
		if !v.form.MatchString(v.value) {
			return nil, fmt.Errorf("%w: the handoff's %s is not in its form", ErrRequest, name)
		}
		out[name] = v.value
	}
	return out, nil
}

// checkHandoff holds what an ESCALATE says of its handoff before anything is written: only an ESCALATE names HandoffStepOf, in the shape of a decision ID, and the matter is masked and in form.
func checkHandoff(r Request) error {
	if _, err := r.HandoffMatter.members(); err != nil {
		return err
	}
	if r.HandoffStepOf != "" && (r.Decision.Outcome() != decide.Escalate || r.DispositionDecisionID != "" || !decisionRe.MatchString(r.HandoffStepOf)) {
		return fmt.Errorf("%w: only an ESCALATE reached on a step of a handoff names that handoff's decision", ErrRequest)
	}
	return nil
}

// bindHandoff adds to the DECISION_MADE payload of an ESCALATE what makes it a handoff (REQ-TRU-010; A1855, A1867, A1879, A2044). An ESCALATE of its own says three things:
//   - what it is about;
//   - always, the mode in force, for the capability it is about or, when it names none, for the tenant: only a matter decided in ASSISTED or GOVERNED can be opened;
//   - for a capability that is OFF or READ, the mode in force for the tenant too: nobody can open such a handoff, and the console raises it when the tenant is live (A2121);
//   - the setting in force, when there is one, so that a later change moves nothing already decided.
//
// An ESCALATE reached on a step of a handoff is no handoff: it names the disposition it follows, which Write has checked is an ESCALATE of the same tenant and intent, and carries nothing else.
func (w *Writer) bindHandoff(ctx context.Context, tx pgx.Tx, r Request, payload map[string]any) (*HandoffUnopenable, error) {
	var unopenable *HandoffUnopenable
	if r.Decision.Outcome() != decide.Escalate {
		return unopenable, nil
	}
	if r.HandoffStepOf != "" {
		payload["disposition_decision_id"] = r.HandoffStepOf
		return unopenable, nil
	}
	matter, err := r.HandoffMatter.members()
	if err != nil {
		return nil, err
	}
	payload["handoff"] = matter
	if w.HandoffModes != nil {
		m, err := w.HandoffModes.ModeInForce(ctx, tx, r.TenantID, r.HandoffCapabilityID)
		if err != nil {
			return nil, fmt.Errorf("%sread the mode of the handoff: %w", errPrefix, err)
		}
		payload["mode"] = m.String()
		if m < modes.Shadow {
			tenant, err := w.HandoffModes.ModeInForce(ctx, tx, r.TenantID, "")
			if err != nil {
				return nil, fmt.Errorf("%sread the mode of the tenant: %w", errPrefix, err)
			}
			payload["tenant_mode"] = tenant.String()
			unopenable = &HandoffUnopenable{Mode: m, Raised: tenant >= modes.Assisted}
		}
	}
	if w.Handoffs == nil {
		return unopenable, nil
	}
	s, found, err := w.Handoffs.InForce(ctx, tx, r.HandoffCapabilityID)
	switch {
	case err != nil:
		return nil, fmt.Errorf("%sread the handoff setting: %w", errPrefix, err)
	case !found:
		return unopenable, nil
	case s.Version < 1:
		return nil, errors.New(errPrefix + "the handoff setting names no version")
	}
	payload["handoff_setting"] = map[string]any{"capability_id": s.CapabilityID, "config_version": s.Version}
	return unopenable, nil
}
