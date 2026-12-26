package main

// TRU-24 (REQ-TRU-017, REQ-SEC-004; INV-17; A1787; SYNTHETIC): the composition of the standing source. The route and the grant path get the router; production composes no real source (no adapter exists), so a
// real tenant is never shown in force and a real tenant with ASSISTED or GOVERNED stops the core from starting. Against a real PostgreSQL for the start-up check.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/testpg"
	"github.com/Noemai-org/noema/services/core/migrations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/db"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestTheRouterIsComposedWithNoRealSourceInProduction(t *testing.T) {
	router, pg, err := composeStanding(osEnv(envMap{}), ccPools(t, "ten_aa"), time.Second)
	if err != nil || router == nil || pg == nil || router.HasReal() {
		t.Fatalf("router %v, pg %v, real %v, err %v", router, pg, router != nil && router.HasReal(), err)
	}
	if r, p, err := composeStanding(osEnv(envMap{}), nil, time.Second); r != nil || p != nil || err != nil {
		t.Errorf("no logins: %v %v %v", r, p, err)
	}
	if r, _, err := composeStanding(osEnv(envMap{}), ccPools(t, "ten_aa"), 0); r != nil || err != nil {
		t.Errorf("no bound: %v %v", r, err)
	}
}

func TestTheRouteAndTheGrantPathBothGetTheStandingSource(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC))
	env := osEnv(envMap{EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public", EnvGrantKeyMaxActive: "2"})
	cfg, _, err := buildConfirmations(env, clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil)
	if err != nil || cfg == nil || cfg.Standing == nil || cfg.Labels == nil || cfg.Refusals == nil {
		t.Fatalf("route: %+v %v", cfg, err)
	}
	src, err := decisionStanding(decisionInputs{Env: env, RequestPools: ccPools(t, "ten_aa")})
	if err != nil || src == nil {
		t.Fatalf("grant path: %v %v", src, err)
	}
	// without the bound or the logins there is no source, which refuses (fail closed)
	if src, err := decisionStanding(decisionInputs{Env: osEnv(envMap{}), RequestPools: ccPools(t, "ten_aa")}); src != nil || err != nil {
		t.Fatalf("no bound: %v %v", src, err)
	}
	if src, err := decisionStanding(decisionInputs{Env: env}); src != nil || err != nil {
		t.Fatalf("no logins: %v %v", src, err)
	}
	if _, err := decisionStanding(decisionInputs{Env: osEnv(envMap{EnvConfirmationTimeout: "0"}), RequestPools: ccPools(t, "ten_aa")}); err == nil {
		t.Fatal("a zero bound was accepted")
	}
}

func TestTheCoreDoesNotStartWithARealTenantInAssistedAndNoRealSource(t *testing.T) { // A1787
	admin, dsn := testpg.NewDatabase(t)
	c, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if _, err := db.Migrate(c, admin, migrations.FS); err != nil {
		t.Fatal(err)
	}
	logins := map[string]*pgxpool.Pool{}
	admins := map[string]*pgxpool.Pool{}
	for _, id := range []string{"ten_aa", "ten_bb", "ten_cc"} {
		if _, err := admin.Exec(c, `INSERT INTO tenant (tenant_id, name) VALUES ($1, 'Synthetic')`, id); err != nil {
			t.Fatal(err)
		}
		logins[id] = testpg.TenantLogin(t, admin, dsn, "trust_rw", id)
		admins[id] = testpg.EmitterLogin(t, admin, dsn, id, "admin")
	}
	if _, err := admin.Exec(c, `SELECT tenant_class_set('ten_bb', 'SYNTHETIC')`); err != nil {
		t.Fatal(err)
	}
	router, pg, err := composeStanding(osEnv(envMap{}), logins, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := checkStandingAtStart(c, router, pg, logins, 5*time.Second); err != nil {
		t.Fatalf("no tenant has a write mode: %v", err)
	}
	set := func(tenant string) {
		if _, err := admins[tenant].Exec(c, `SELECT capability_mode_apply_t('tst.cap.one', '', 0, true, 'ASSISTED', NULL, NULL, 'operator:op_x', now())`); err != nil {
			t.Fatal(err)
		}
	}
	set("ten_bb") // synthetic: allowed
	if err := checkStandingAtStart(c, router, pg, logins, 5*time.Second); err != nil {
		t.Fatalf("a synthetic tenant in ASSISTED: %v", err)
	}
	set("ten_aa") // real
	err = checkStandingAtStart(c, router, pg, logins, 5*time.Second)
	if !errors.Is(err, standing.ErrRealSourceRequired) {
		t.Fatalf("a real tenant in ASSISTED with no real source: %v", err)
	}
	// the route is not built for such a core: the refusal reaches newProcess through buildConfirmationRoute
	if router.HasReal() {
		t.Fatal("production composed a real source")
	}
}

// noStandingStart is a test stand-in for the start-up check, for compositions whose pools are lazy and cannot answer.
func noStandingStart(context.Context, *standing.Router, *standing.Pg, map[string]*pgxpool.Pool, time.Duration) error {
	return nil
}

// A1787: a start-up refusal stops the composition, and so does a doubt: with the real check and pools that cannot answer the core does not start.
func TestAStartUpRefusalOrADoubtStopsTheCore(t *testing.T) {
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	e := mcEnv(t)
	e[EnvTrustKeyDir], e[EnvTrustKeyMaxActive], e[EnvConfirmationTimeout] = keys, "2", "1000"
	refuse := mcDeps(&loaded{}, &mcCalls{})
	refuse.StandingStart = func(context.Context, *standing.Router, *standing.Pg, map[string]*pgxpool.Pool, time.Duration) error {
		return standing.ErrRealSourceRequired
	}
	if _, _, _, err := mcBuild(t, e, refuse); !errors.Is(err, standing.ErrRealSourceRequired) {
		t.Fatalf("a refusal to start: %v", err)
	}
	real := mcDeps(&loaded{}, &mcCalls{})
	real.StandingStart = nil // the real check, over pools that cannot answer
	if _, _, _, err := mcBuild(t, e, real); err == nil {
		t.Fatal("the core started on a doubt")
	}
}
