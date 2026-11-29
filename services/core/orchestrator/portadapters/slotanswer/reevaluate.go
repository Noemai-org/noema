package slotanswer

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// ErrNotBuilt is the red stub's answer.
var ErrNotBuilt = errors.New("slotanswer: not built")

// Reevaluator is the handler's Intake over the orchestrator's own ports (A786 part 3; A743): it reads the evidence for the saved version and has Trust decide again. Red stub: not built.
type Reevaluator struct {
	Evidence orchestrator.Evidence
	Trust    orchestrator.Trust
	// Role gives the session's role for Trust (the principal's role comes from the authenticated session, never from the answer, INV-12). No role is no evaluation.
	Role func(understanding.Session) (string, bool)
}

// Reevaluate returns the outcome name of Trust's new decision over the intent reference.
func (r Reevaluator) Reevaluate(ctx context.Context, s understanding.Session, intentRef string) (string, error) {
	return "", ErrNotBuilt
}
