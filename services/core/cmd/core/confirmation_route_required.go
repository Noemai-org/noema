package main

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// confirmation_route_required.go is the start-up rule of A2136 (A1787; REQ-TRU-009, REQ-TRU-017; INV-12, INV-16; AGENT-16): for a real tenant the confirmation route is required, and the core refuses to
// start without it. A tenant is real unless it was provisioned as SYNTHETIC; a class that cannot be read is a doubt, and a doubt stops the core. Until now the A1787 check ran only when the route was built,
// so a core with a real tenant and no route (the route's bound unset, the Trust key unmounted) started and refused every approval; it does not start now. The route's bound has no default (AGENT-16): when
// neither it nor the Trust database bound is set, nothing can be read and nothing can be shown to be synthetic, so the core refuses and names the setting.
//
// For a synthetic tenant on a core that starts without the route, a write that needs a confirmation is refused (routeGuardedConfirmations): Trust ends the evaluation without opening a request that nobody
// can answer and without a grant.

// ErrConfirmationRouteRequired is the refusal to start: the confirmation route is not built and a tenant is real, or it could not be shown that none is. The error names the tenants and the missing part and
// never a value.
var ErrConfirmationRouteRequired = errors.New("cmd/core: the confirmation route is required for a real tenant and is not built")

// ErrConfirmationRouteNotBuilt is the refusal of a write that needs a confirmation on a core that has no route to answer it.
var ErrConfirmationRouteNotBuilt = errors.New("cmd/core: the confirmation route is not built, so a write that needs a confirmation is refused")

// routeStartCheck is the shape of checkConfirmationRouteAtStart; why says which part of the route is missing.
type routeStartCheck func(ctx context.Context, env Env, logins map[string]*pgxpool.Pool, why string) error

// requireRouteForRealTenants refuses (ErrConfirmationRouteRequired) when any of the tenants is not of the SYNTHETIC class, an unknown class included, or when a class cannot be read.
func requireRouteForRealTenants(ctx context.Context, f standing.Classes, tenants []string, why string) error {
	sorted := append([]string(nil), tenants...)
	sort.Strings(sorted)
	var real, doubt []string
	for _, tenant := range sorted {
		class, err := f.ClassOf(ctx, tenant)
		switch {
		case err != nil:
			doubt = append(doubt, tenant)
		case class != standing.ClassSynthetic:
			real = append(real, tenant)
		}
	}
	switch {
	case len(real) > 0:
		return fmt.Errorf("%w: %s (%s)", ErrConfirmationRouteRequired, strings.Join(real, ", "), why)
	case len(doubt) > 0:
		return fmt.Errorf("%w: the class of %s could not be read, so no tenant is shown to be synthetic (%s)", ErrConfirmationRouteRequired, strings.Join(doubt, ", "), why)
	}
	return nil
}

// checkConfirmationRouteAtStart is the real check. It reads the tenants' classes as each tenant's own Trust login, bounded by the route's own setting or, if that is unset, by the Trust database bound;
// with neither it refuses, naming the route's setting. It is called only when the route is not built.
func checkConfirmationRouteAtStart(ctx context.Context, env Env, logins map[string]*pgxpool.Pool, why string) error {
	if len(logins) == 0 {
		return nil // Trust has no login: nothing can decide or approve, and /readyz names it
	}
	var timeout time.Duration
	var err error
	switch {
	case env.Getenv(EnvConfirmationTimeout) != "":
		timeout, err = recorderSettingMS(env, EnvConfirmationTimeout)
	case env.Getenv(EnvTrustDBTimeout) != "":
		timeout, err = recorderSettingMS(env, EnvTrustDBTimeout)
	default:
		return fmt.Errorf("%w: %s is required, with no default, so that no tenant need be assumed real (%s)", ErrConfirmationRouteRequired, EnvConfirmationTimeout, why)
	}
	if err != nil {
		return err
	}
	pg, err := standing.NewPg(logins, timeout)
	if err != nil {
		return fmt.Errorf("cmd/core: the tenant class reader: %w", err)
	}
	tenants := make([]string, 0, len(logins))
	for t := range logins {
		tenants = append(tenants, t)
	}
	c, cancel := context.WithTimeout(ctx, timeout*time.Duration(len(tenants)+1))
	defer cancel()
	return requireRouteForRealTenants(c, pg, tenants, why)
}

// confirmationRouteBuildable says whether the route's own settings are all given: its bound and the Trust signing key the route's appender needs. It reads settings and loads nothing.
func confirmationRouteBuildable(env Env) bool {
	return env.Getenv(EnvConfirmationTimeout) != "" && env.Getenv(EnvTrustKeyDir) != "" && env.Getenv(EnvTrustKeyMaxActive) != ""
}

// routeGuardedConfirmations refuses a write that needs a confirmation when there is no route to answer one: the answer that would open a request, or wait on one, is an error, which Trust ends as UNKNOWN (no
// request, no grant, INV-16). An answer that needs no confirmation, and an answer already given, declined or refused, pass unchanged.
type routeGuardedConfirmations struct {
	inner          intake.Confirmations
	routeBuildable bool
}

var _ intake.Confirmations = routeGuardedConfirmations{}

func (g routeGuardedConfirmations) Status(ctx context.Context, a intake.AdmittedIntent, f intake.FreshBinding) (intake.Confirmation, error) {
	c, err := g.inner.Status(ctx, a, f)
	if err != nil || g.routeBuildable {
		return c, err
	}
	if c.Status == intake.ConfirmationPending {
		return intake.Confirmation{}, ErrConfirmationRouteNotBuilt
	}
	return c, nil
}
