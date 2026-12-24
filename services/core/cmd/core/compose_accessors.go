package main

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// compose_accessors.go exposes two parts the composition already builds, and builds nothing (A1022; INV-12, INV-29): the Trust Record signer, which the Evidence seal appends under, and each
// tenant's evidence login. They are read-only views: no key is loaded and no connection is opened here.

// TrustSigner is the core-trust Record signing ring the wiring built for the freeze row, or nil when it did not build one.
func (w trustWired) TrustSigner() chain.Signer { return w.signer }

// Classifier is the Evidence reconciler the wiring built, or nil when it did not build one.
func (w trustWired) Classifier() readseal.Reconciler { return w.classifier }

// Appender is the core-evidence Record appender the evidence logins append under, or nil when there is no evidence login.
func (t tenantInjectionRecorder) Appender() *chain.Appender {
	for _, r := range t {
		if r != nil && r.Appender != nil {
			return r.Appender
		}
	}
	return nil
}

// Login is the tenant's own evidence login pool, or false when the tenant has none.
func (t tenantInjectionRecorder) Login(tenantID string) (*pgxpool.Pool, bool) {
	r, ok := t[tenantID]
	if !ok || r == nil || r.Pool == nil {
		return nil, false
	}
	return r.Pool, true
}

// heldEvidence is the part of the held Evidence read that the Trust wiring knows: the connector, the router and the classifier of each pack. Without a connector, a router or a pack registry it
// is empty and nothing is held.
func (w trustWired) heldEvidence(reg *packRegistry) heldEvidenceIn {
	src, ok := w.HeldSource.(heldConnector)
	if !ok || w.Routed == nil || reg == nil || len(w.HeldClassifiers) == 0 {
		return heldEvidenceIn{}
	}
	return heldEvidenceIn{Src: src, Router: w.Routed.router, Reg: reg, Classifiers: w.HeldClassifiers}
}
