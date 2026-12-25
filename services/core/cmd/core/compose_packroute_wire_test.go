package main

// TRU-19 (A1174, A1180, A1161; N16; REQ-TRU-016, REQ-SEC-004, REQ-OPS-003; INV-12, INV-14, INV-16; AGENT-13, AGENT-16): the composition routes the Trust ports only when it has pack sets,
// needs the escalation graph and a Trust login for each served tenant to do it, and stops (never serves the single pack) when two packs of one tenant declare the same capability or node.
// Every pack, tenant and login here is SYNTHETIC; the pools connect lazily and nothing is dialled.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func lazyLogin(t *testing.T) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), "postgres://synthetic@127.0.0.1:1/db?pool_min_conns=0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func routedIn(t *testing.T, graph string) trustWiringIn {
	t.Helper()
	env := envMap{}
	if graph != "" {
		env[EnvTrustEscalationGraph] = graph
	}
	r, err := newPackRouter(routeWorld(t))
	if err != nil {
		t.Fatal(err)
	}
	own, err := r.PackOfCapability("ten_bb", routeFinCap)
	if err != nil {
		t.Fatal(err)
	}
	return trustWiringIn{Env: Env{Getenv: env.get}, Pack: own.Pack, Pools: map[string]*pgxpool.Pool{"ten_aa": lazyLogin(t), "ten_bb": lazyLogin(t)}}
}

func TestWithNoPackSetsTheTrustPortsAreNotRouted(t *testing.T) {
	t.Parallel()
	rt, err := buildRoutedTrust(routedIn(t, syntheticEscalationGraph), nil, time.Second)
	if err != nil || rt != nil {
		t.Fatalf("no sets: %v, %v; want no routed ports and no error", rt, err)
	}
}

func TestRoutingNeedsTheEscalationGraphAndTheDatabaseDeadlineAndNamesNoValue(t *testing.T) {
	t.Parallel()
	sets := routeWorld(t)
	_, err := buildRoutedTrust(routedIn(t, ""), sets, time.Second)
	if err == nil || !strings.Contains(err.Error(), EnvTrustEscalationGraph) {
		t.Errorf("no graph setting: %v; want an error naming %s", err, EnvTrustEscalationGraph)
	}
	if _, err = buildRoutedTrust(routedIn(t, syntheticEscalationGraph), sets, 0); err == nil {
		t.Errorf("no database deadline: want an error")
	}
	in := routedIn(t, syntheticEscalationGraph)
	in.Pools = nil
	if _, err = buildRoutedTrust(in, sets, time.Second); err == nil {
		t.Errorf("no Trust login: want an error")
	}
	for _, tenant := range []string{"ten_aa", "ten_bb"} {
		if err != nil && strings.Contains(err.Error(), tenant) {
			t.Errorf("the error names a tenant: %v", err)
		}
	}
}

func TestTwoPacksOfOneTenantThatDeclareTheSameCapabilityStopTheRouting(t *testing.T) {
	t.Parallel()
	members := routeFinMembers(t)
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{routeFinRef: members, "alt@1": members})}
	_, err := buildRoutedTrust(routedIn(t, syntheticEscalationGraph), sets, time.Second)
	if !errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("one pack under two refs: %v; want errPackRouteAmbiguous (the process stops, it never serves the single pack)", err)
	}
}

func TestTheRoutedPortsAreBuiltForTenantsWithSetsAndAnswerOnlyForThem(t *testing.T) {
	t.Parallel()
	rt, err := buildRoutedTrust(routedIn(t, syntheticEscalationGraph), routeWorld(t), time.Second)
	if err != nil || rt == nil {
		t.Fatalf("routed ports: %v, %v", rt, err)
	}
	if _, err := rt.Check(context.Background(), "ten_zz", routeFinCap, routeRole); !errors.Is(err, errPackRouteUnknown) {
		t.Errorf("a tenant with no set: %v; want errPackRouteUnknown", err)
	}
	if c, err := rt.Check(context.Background(), "ten_bb", routeFinCap, routeRole); err != nil || !c.Registered {
		t.Errorf("a tenant with a set: %+v, %v; want registered", c, err)
	}
}

// SR on noema#1501 (37949340): with NOEMA_PACK_SET_ROOT given and no tenant bound, the sets are an EMPTY map, not no map. The Trust ports are still routed, and the router refuses every tenant; the
// single pack never serves one (A1161, INV-12, INV-16). Only "no sets asked for" (a nil map) leaves the single pack.
func TestWithTheRootGivenAndNoTenantBoundTheTrustPortsAreRoutedAndRefuseEveryTenant(t *testing.T) {
	t.Parallel()
	rt, err := buildRoutedTrust(routedIn(t, syntheticEscalationGraph), map[string]packset.Set{}, time.Second)
	if err != nil || rt == nil {
		t.Fatalf("an empty map of sets: %v, %v; want routed ports that refuse everyone", rt, err)
	}
	if _, err := rt.Check(context.Background(), "ten_aa", routeFinCap, routeRole); !errors.Is(err, errPackRouteUnknown) {
		t.Errorf("a tenant when no tenant is bound: %v; want errPackRouteUnknown", err)
	}
	if on, err := rt.Enabled(context.Background(), "ten_aa"); on || !errors.Is(err, errPackRouteUnknown) {
		t.Errorf("Enabled when no tenant is bound: %v, %v; want false and errPackRouteUnknown", on, err)
	}
}

func TestBuildPackSetsWithTheRootAndNoBoundTenantGivesAnEmptyMapNotNil(t *testing.T) {
	t.Parallel()
	in := packSetsIn{Env: ldEnv(ldRoot(t, routeFinRef)), Clock: clock.NewManual(time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)), Pools: map[string]*pgxpool.Pool{"ten_aa": lazyLogin(t)}, Timeout: time.Second}
	sets, err := buildPackSets(context.Background(), in)
	if err != nil || sets == nil || len(sets) != 0 {
		t.Fatalf("root given, no tenant served: %v, %v; want an empty map that is not nil", sets, err)
	}
	if sets, err = buildPackSets(context.Background(), packSetsIn{Env: Env{Getenv: envMap{}.get}}); err != nil || sets != nil {
		t.Fatalf("no root: %v, %v; want nil", sets, err)
	}
}
