package main

import (
	"context"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

// compose_standing.go composes the standing source of the approval path (TRU-24, A1787; REQ-TRU-017 (b), (d); INV-17): a router over the tenant's class that answers a SYNTHETIC tenant with the labelled
// synthetic source and a real tenant with the real source, which is composed only when the NOEMA_IDP_* settings are all given (compose_idp.go; A2029). With no
// real source a real tenant is never shown in force, and a real tenant that has ASSISTED or GOVERNED set stops the core from starting (checkStandingAtStart).

// realStandingSource is the one place a real source would be composed: from an Authority, an adapter to the enterprise's identity provider that is an Authenticator of the session seam (P6). None exists, so it
// returns nil: a named gap, not a default (status/TRU-24.md). Adding an adapter changes this function and nothing else.
func realStandingSource(env Env, susp standing.Suspensions) (confirm.StandingSource, error) {
	return idpStanding(env, susp) // TRU-RELEASE-2b (A2029): the adapter to the enterprise's identity provider when its settings are all given; nil when none is
}

// composeStanding builds the router over the tenants' Trust logins. With no logins or a non-positive bound it composes nothing: the route then has no source and refuses every answer.
func composeStanding(env Env, logins map[string]*pgxpool.Pool, timeout time.Duration) (*standing.Router, *standing.Pg, error) {
	if len(logins) == 0 || timeout <= 0 {
		return nil, nil, nil
	}
	pg, err := standing.NewPg(logins, timeout)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the standing reader: %w", err)
	}
	syn, err := standing.NewSynthetic(pg)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the synthetic standing source: %w", err)
	}
	real, err := realStandingSource(env, pg)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the real standing source: %w", err)
	}
	router, err := standing.NewRouter(pg, real, syn)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the standing router: %w", err)
	}
	return router, pg, nil
}

// standingStartCheck is the shape of checkStandingAtStart.
type standingStartCheck func(ctx context.Context, router *standing.Router, pg *standing.Pg, logins map[string]*pgxpool.Pool, timeout time.Duration) error

// checkStandingAtStart refuses to start (A1787) when a tenant that is not of the SYNTHETIC class has ASSISTED or GOVERNED set and no real source is composed. A class or a mode that cannot be read is a
// refusal too. The error names the tenants and never a value.
func checkStandingAtStart(ctx context.Context, router *standing.Router, pg *standing.Pg, logins map[string]*pgxpool.Pool, timeout time.Duration) error {
	if router == nil || pg == nil {
		return nil // nothing composed: the route refuses every answer, and no grant rests on an approval
	}
	tenants := make([]string, 0, len(logins))
	for t := range logins {
		tenants = append(tenants, t)
	}
	sort.Strings(tenants)
	c, cancel := context.WithTimeout(ctx, timeout*time.Duration(len(tenants)+1))
	defer cancel()
	return standing.CheckStart(c, pg, tenants, router.HasReal())
}
