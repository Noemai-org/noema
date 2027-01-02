package main

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpg2"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/confirm"
)

func ccPools(t *testing.T, tenants ...string) map[string]*pgxpool.Pool {
	t.Helper()
	out := map[string]*pgxpool.Pool{}
	for _, tn := range tenants {
		p, err := pgxpool.New(context.Background(), "postgres://synthetic@127.0.0.1:1/db") // lazy: nothing is dialled
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(p.Close)
		out[tn] = p
	}
	return out
}

// REQ-TRU-009, INV-11, INV-12, AGENT-16 (A341, A724): the confirmation route's store is built over each tenant's own Trust login, with a required bound, and a tenant with no login finds nothing.
func TestTheConfirmationRouteIsBuiltOverTheTenantsTrustLoginsWithARequiredBound(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC))
	env := osEnv(envMap{EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public", EnvGrantKeyMaxActive: "2"})
	cfg, gap, err := buildConfirmations(env, clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil)
	if err != nil || cfg == nil || gap != "" {
		t.Fatalf("config %v, gap %q, err %v; want it built", cfg, gap, err)
	}
	if st, ok := cfg.Requests.(kindStores); !ok || st.confirmationStores["ten_aa"].Verifier == nil { // A2276: the route's store verifies the request signature; BEN-39 P6b wraps it with the read of the requester's kind
		t.Errorf("the route's store holds no verifier: %T", cfg.Requests)
	}
	if _, found, err := cfg.Requests.Lookup(context.Background(), "ten_zz", "cfr_ABC12"); found || err != nil {
		t.Errorf("a tenant with no login: found %v, err %v; want not found and no error", found, err)
	}
	if _, _, err := buildConfirmations(osEnv(envMap{EnvConfirmationTimeout: "0"}), clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil); err == nil {
		t.Error("a zero bound was accepted")
	}
	cfg, gap, err = buildConfirmations(osEnv(envMap{}), clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil)
	if err != nil || cfg != nil || gap == "" {
		t.Errorf("no bound: config %v, gap %q, err %v; want a named gap", cfg, gap, err)
	}
}

// The store's own errors map to the route's: an answered request is ErrConfirmationAnswered, an expired one ErrConfirmationExpired.
func TestTheStoresErrorsMapToTheRoutes(t *testing.T) {
	if !errors.Is(mapConfirmationError(trustpg2.ErrAlreadyAnswered), ErrConfirmationAnswered) || !errors.Is(mapConfirmationError(trustpg2.ErrRequestExpired), ErrConfirmationExpired) {
		t.Error("a store error did not map to the route's")
	}
	if err := mapConfirmationError(errors.New("db")); errors.Is(err, ErrConfirmationAnswered) || errors.Is(err, ErrConfirmationExpired) {
		t.Error("an unrelated error was mapped")
	}
	_ = confirm.StoredRequest{}
}

// A798 (A341): the confirmation route is built on the healthy path too, where every Trust adapter is built and there is no UnbuiltAdaptersError, and on the path that still names gaps.
func TestTheConfirmationRouteIsBuiltWhenTrustIsFullyBuilt(t *testing.T) {
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	e := mcEnv(t)
	e[EnvTrustKeyDir], e[EnvTrustKeyMaxActive], e[EnvConfirmationTimeout] = keys, "2", "1000"
	c, _, closer, err := mcBuild(t, e, mcDeps(&loaded{}, &mcCalls{}))
	if err != nil {
		t.Fatalf("the process must start: %v", err)
	}
	defer closer()
	if c.Confirmations == nil {
		t.Error("the confirmation route is not built on the healthy path")
	}
}

// BEN-39 P6b item 10 (A1678): the production route's store says the requester's kind, so the route resolves with it (a store that cannot answers nothing); a tenant with no login
// has no kind, never a person's.
func TestTheProductionConfirmationStoreSaysTheRequestersKind(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC))
	cfg, _, err := buildConfirmations(osEnv(envMap{EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public", EnvGrantKeyMaxActive: "2"}), clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil)
	if err != nil || cfg == nil {
		t.Fatalf("%v %v", cfg, err)
	}
	kinds, ok := cfg.Requests.(requesterKinds)
	if !ok {
		t.Fatal("the production store cannot say the requester's kind: the route would answer nothing")
	}
	if kind, err := kinds.RequesterKind(context.Background(), "ten_zz", "cfr_ABC12"); err == nil {
		t.Fatalf("a tenant with no login read as %q", kind)
	}
	if _, ok := cfg.Requests.(confirmationIntents); !ok {
		t.Fatal("the continuation can no longer read the request's intent")
	}
}

// A2276: an answer is stored only for a request Trust signed, so without Trust's public key directory and the rotation overlap there is no route: a named gap, never a route that refuses every answer.
func TestTheConfirmationRouteIsAGapWithoutTrustsPublicKeyDirectoryAndTheOverlap(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 11, 28, 9, 0, 0, 0, time.UTC))
	for name, e := range map[string]envMap{
		"no directory": {EnvConfirmationTimeout: "1000", EnvGrantKeyMaxActive: "2"},
		"no overlap":   {EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public"},
	} {
		cfg, gap, err := buildConfirmations(osEnv(e), clk, ids.New(clk, nil), ccPools(t, "ten_aa"), &chain.Appender{}, nil)
		if err != nil || cfg != nil || gap == "" || !strings.Contains(gap, "confirmations:") {
			t.Errorf("%s: config %v, gap %q, err %v; want no route and a named gap", name, cfg, gap, err)
		}
	}
}

// SR condition 6 (A2276; REQ-SEC-005, INV-29): a deployment without Trust's public key directory or the rotation overlap has no confirmation route, and /readyz says which setting is missing, in fixed
// text and with no value, after "confirmation route", as it does for the Outcome watch. With both settings the list is empty.
func TestReadyzNamesTheKeySettingsTheConfirmationRouteIsMissing(t *testing.T) {
	clk := clock.NewManual(time.Date(2026, 12, 26, 9, 0, 0, 0, time.UTC))
	for name, tc := range map[string]struct {
		env  envMap
		want []string
	}{
		"neither":      {envMap{EnvConfirmationTimeout: "1000"}, []string{EnvGrantPublicKeyDir, EnvGrantKeyMaxActive}},
		"no directory": {envMap{EnvConfirmationTimeout: "1000", EnvGrantKeyMaxActive: "2"}, []string{EnvGrantPublicKeyDir}},
		"no overlap":   {envMap{EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public"}, []string{EnvGrantKeyMaxActive}},
		"both":         {envMap{EnvConfirmationTimeout: "1000", EnvGrantPublicKeyDir: "/synthetic/trust-public", EnvGrantKeyMaxActive: "2"}, nil},
	} {
		var c Components
		if err := buildConfirmationRoute(context.Background(), osEnv(tc.env), clk, ids.New(clk, nil), ccPools(t, "ten_aa"), nil, nil, func(context.Context, Env, map[string]*pgxpool.Pool, string) error { return nil }, nil, &c); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Join(c.ConfirmationsUnbuilt, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%s: unbuilt %v, want %v", name, c.ConfirmationsUnbuilt, tc.want)
		}
		if c.Confirmations != nil {
			t.Errorf("%s: the route was built over a composition with no appender", name)
		}
		_, reason := composeReadiness(c, nil)()
		for _, n := range tc.want {
			if !strings.Contains(reason, "confirmation route: "+n+" missing") {
				t.Errorf("%s: /readyz says %q, want it to name %s", name, reason, n)
			}
		}
		if len(tc.want) == 0 && strings.Contains(reason, "confirmation route: ") {
			t.Errorf("%s: /readyz names a missing setting: %q", name, reason)
		}
	}
}
