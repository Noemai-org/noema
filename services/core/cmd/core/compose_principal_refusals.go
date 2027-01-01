package main

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/edge/session"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
)

// compose_principal_refusals.go wires the Record's side of A2135 (REQ-SEC-001, REQ-AUD-001; record-event.v4 minor 4.17): the refusal of a sign-in for a principal whose id holds a colon is written, as
// SECURITY_EVENT PRINCIPAL_REFUSED, in the chain of the tenant the verified token names, through that tenant's own Trust login (the confirmation stores). A tenant with no store is an error and never
// another tenant's chain (INV-12). The bound is the confirmation route's own timeout, a setting with no default.

type principalRefuser interface {
	NotePrincipalRefused(ctx context.Context, in trustpg2.PrincipalRefusedInput) error
}

// ErrNoRefusalStore marks a tenant that has no Trust login to write the refusal as: it is not recorded, and the sign-in is refused all the same.
var ErrNoRefusalStore = errors.New("cmd/core: no Trust login is configured for the tenant of the refused principal")

type tenantRefusals struct {
	by      map[string]principalRefuser
	timeout time.Duration
}

var _ session.PrincipalRefusalSink = tenantRefusals{}

func (t tenantRefusals) PrincipalRefused(ctx context.Context, r session.PrincipalRefusal) error {
	st, ok := t.by[r.TenantID]
	if !ok || st == nil {
		return ErrNoRefusalStore
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), t.timeout)
	defer cancel()
	return st.NotePrincipalRefused(ctx, trustpg2.PrincipalRefusedInput{TenantID: r.TenantID, CorrelationID: r.CorrelationID, AuthnRef: r.AuthnRef, Reason: r.Reason, IDDigest: r.IDDigest})
}

// principalRefusalSink is the sink over the confirmation route's per-tenant stores, or nil when the route is not built (no Trust logins, no appender, no timeout): nothing can be written then, and the
// edge refuses the principal and records nothing.
func principalRefusalSink(c Components) session.PrincipalRefusalSink {
	if c.Confirmations == nil || c.Confirmations.Timeout <= 0 {
		return nil
	}
	var stores confirmationStores
	switch r := c.Confirmations.Requests.(type) {
	case confirmationStores:
		stores = r
	case kindStores:
		stores = r.confirmationStores
	}
	if len(stores) == 0 {
		return nil
	}
	by := make(map[string]principalRefuser, len(stores))
	for tenant, st := range stores {
		by[tenant] = st
	}
	return tenantRefusals{by: by, timeout: c.Confirmations.Timeout}
}
