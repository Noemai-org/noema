package slotanswer

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// Reevaluator is the handler's Intake over the orchestrator's own ports (A786 part 3, A743): after the answer is saved it reads the evidence for the saved version with the Evidence
// port and has Trust decide again over it. It decides nothing itself. The session is the answer's (tenant, principal and authentication from the authenticated session, INV-12); the role
// is the session's own, from Role. Evidence that could not be read is passed on as such: what that means is Trust's to decide, not this adapter's.
type Reevaluator struct {
	Evidence orchestrator.Evidence
	Trust    orchestrator.Trust
	// Role gives the session's role for Trust. A session with no role is not evaluated (fail closed): nothing about the role is taken from the answer.
	Role func(understanding.Session) (string, bool)
}

// Reevaluate returns the outcome name of Trust's new decision over the intent reference `int_<id>@<version>`.
func (r Reevaluator) Reevaluate(ctx context.Context, s understanding.Session, intentRef string) (string, error) {
	if r.Evidence == nil || r.Trust == nil || r.Role == nil || !s.Valid() {
		return "", ErrIncomplete
	}
	if _, _, err := contracts.ParseIntentRef(intentRef); err != nil {
		return "", ErrIncomplete
	}
	role, ok := r.Role(s)
	if !ok || role == "" {
		return "", ErrIncomplete
	}
	os := orchestrator.Session{TenantID: s.TenantID, PrincipalID: s.PrincipalID, Role: role, AuthnRef: s.AuthnRef, PrincipalType: s.PrincipalType, AssertedBy: s.AssertedBy}
	ev, err := r.Evidence.Read(ctx, os, intentRef)
	if err != nil {
		return "", fmt.Errorf("slotanswer: read the evidence: %w", err)
	}
	d, err := r.Trust.Decide(ctx, os, intentRef, ev)
	if err != nil {
		return "", fmt.Errorf("slotanswer: decide again: %w", err)
	}
	return string(d.Outcome), nil
}
