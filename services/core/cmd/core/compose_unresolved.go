package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// noTargetEvidence says in the orchestrator's own words that the evidence adapter refused an intent that names no resolved target (AMB-02; INV-06, INV-19). The refusal stands: nothing was read or
// sealed, and the adapter's error stays in the chain. The runner may then put the intent to Trust with no evidence; it cannot turn the refusal into a read.
type noTargetEvidence struct{ orchestrator.Evidence }

// namesNoTarget wraps the Evidence port of a runner. A missing port stays missing, so the runner is still refused as not wired.
func namesNoTarget(e orchestrator.Evidence) orchestrator.Evidence {
	if e == nil {
		return nil
	}
	return noTargetEvidence{e}
}

func (e noTargetEvidence) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	ref, err := e.Evidence.Read(ctx, s, intentRef)
	if errors.Is(err, readseal.ErrNoTransaction) {
		return orchestrator.EvidenceRef{}, errors.Join(orchestrator.ErrNoTarget, err)
	}
	return ref, err
}
