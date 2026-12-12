package main

// The Evidence port of the composed core: one readseal.Adapter per tenant, each over that tenant's own Trust login (A1000, A935; INV-12). A tenant with no adapter is refused, never served by
// another's.

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// ErrNoEvidenceForTenant marks a tenant that has no Evidence adapter: nothing is read for it and no other tenant's adapter is asked.
var ErrNoEvidenceForTenant = errors.New("cmd/core: no Evidence adapter is configured for this tenant")

// tenantEvidence routes a read to the adapter of the session's tenant.
type tenantEvidence map[string]orchestrator.Evidence

var _ orchestrator.Evidence = tenantEvidence(nil)

func (t tenantEvidence) Read(ctx context.Context, s orchestrator.Session, intentRef string) (orchestrator.EvidenceRef, error) {
	e, ok := t[s.TenantID]
	if !ok || e == nil {
		return orchestrator.EvidenceRef{}, ErrNoEvidenceForTenant
	}
	return e.Read(ctx, s, intentRef)
}
