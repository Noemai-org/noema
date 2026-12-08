package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/record/chain"
)

// compose_accessors.go exposes two parts the composition already builds, and builds nothing (A1022; INV-12, INV-29): the Trust Record signer, which the Evidence seal appends under, and each
// tenant's evidence login. They are read-only views: no key is loaded and no connection is opened here.

// TrustSigner is the core-trust Record signing ring the wiring built for the freeze row, or nil when it did not build one.
func (w trustWired) TrustSigner() chain.Signer { return w.signer }

// Login is the tenant's own evidence login pool, or false when the tenant has none.
func (t tenantInjectionRecorder) Login(tenantID string) (*pgxpool.Pool, bool) {
	r, ok := t[tenantID]
	if !ok || r == nil || r.Pool == nil {
		return nil, false
	}
	return r.Pool, true
}
