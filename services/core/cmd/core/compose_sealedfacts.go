package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	reconcileradapter "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/reconciler"
	"github.com/Noemai-org/noema/services/core/trust/sealedfacts"
)

// compose_sealedfacts.go reads the facts a pack declares from sealed evidence (GW1, A1377, N3; REQ-CAP-006, INV-02, INV-12, INV-14, AGENT-09): the text a write applies and its digest. They are the
// verified payload of the one sealed item of the declared source, never the requester's, a model's or an enterprise field read outside the sealed snapshot. An item that is not exactly one, a
// payload without the member or one that is not text gives none: nothing is guessed. The values are returned to the plan inputs only; this file logs and records none of them.

var errSealedFactsDeclared = errors.New("cmd/core: a pack's limits declare the sealed facts more than once")

type sealedFactsReader struct {
	decl     sealedfacts.Declaration
	payloads PayloadSource
}

var _ reconcileradapter.SealedFactsReader = sealedFactsReader{}

// newSealedFactsReader reads the declaration from the pack's limits files; a pack that declares none gives nil (a valid reader to leave out), and two declarations are an error.
func newSealedFactsReader(limitsFiles map[string][]byte, payloads PayloadSource) (reconcileradapter.SealedFactsReader, error) {
	var decl sealedfacts.Declaration
	var found bool
	for _, raw := range limitsFiles {
		d, err := sealedfacts.Load(raw)
		if err != nil {
			continue
		}
		if found {
			return nil, errSealedFactsDeclared
		}
		decl, found = d, true
	}
	if !found || payloads == nil {
		return nil, nil
	}
	return sealedFactsReader{decl: decl, payloads: payloads}, nil
}

func (r sealedFactsReader) SealedFactsOf(ctx context.Context, tenantID string, items []layer.Item) (map[string]string, error) {
	var from []layer.Item
	for _, it := range items {
		if it.Source == r.decl.Source {
			from = append(from, it)
		}
	}
	if len(from) != 1 || from[0].Status != contracts.EnumsV1FactStatusKNOWN {
		return nil, nil // none, two items of one source, or one the source did not call final and whole (INV-19): nothing is chosen or guessed
	}
	payload, err := r.payloads.Payload(ctx, tenantID, from[0])
	if err != nil {
		return nil, err
	}
	facts, ok := r.decl.Read(payload)
	if !ok {
		return nil, nil
	}
	return facts, nil
}
