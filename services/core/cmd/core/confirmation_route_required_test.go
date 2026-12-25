package main

// TRU-RELEASE-2c, A2136 (A1787; REQ-TRU-009, REQ-TRU-017; INV-12, INV-16; AGENT-16): for a real tenant the confirmation route is required, and the core refuses to start without it. A tenant is real unless it
// was provisioned as synthetic; a class that cannot be read is a doubt, and a doubt stops the core. The route needs its bound, a setting with no default: without it nothing can be shown to be synthetic.
// For a synthetic tenant that starts without the route, a write that needs a confirmation is refused, not asked for: no request is opened that nobody can answer. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/standing"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type classes map[string]standing.Class

func (c classes) ClassOf(_ context.Context, tenant string) (standing.Class, error) {
	k, ok := c[tenant]
	if !ok {
		return "", errors.New("no such tenant")
	}
	return k, nil
}

func TestARealTenantNeedsTheConfirmationRoute(t *testing.T) {
	ctx := context.Background()
	why := "confirmations: the Trust logins, the appender or the clock are not built"
	for name, tc := range map[string]struct {
		classes classes
		refused bool
	}{
		"one real tenant":                 {classes{"ten_aa": standing.ClassReal}, true},
		"a real tenant among synthetic":   {classes{"ten_aa": standing.ClassSynthetic, "ten_bb": standing.ClassReal, "ten_cc": standing.ClassSynthetic}, true},
		"only synthetic tenants":          {classes{"ten_aa": standing.ClassSynthetic, "ten_bb": standing.ClassSynthetic}, false},
		"a class that is not a known one": {classes{"ten_aa": standing.Class("OTHER")}, true},
	} {
		err := requireRouteForRealTenants(ctx, tc.classes, []string{"ten_aa", "ten_bb", "ten_cc"}[:len(tc.classes)], why)
		if tc.refused != errors.Is(err, ErrConfirmationRouteRequired) {
			t.Errorf("%s: %v", name, err)
		}
		if err != nil && (strings.Contains(err.Error(), "REAL") || !strings.Contains(err.Error(), "ten_") && tc.refused) {
			t.Errorf("%s: the error names a value or no tenant: %v", name, err)
		}
	}
	// a doubt stops the core: a tenant whose class cannot be read
	if err := requireRouteForRealTenants(ctx, classes{}, []string{"ten_aa"}, why); !errors.Is(err, ErrConfirmationRouteRequired) {
		t.Errorf("a class that cannot be read: %v", err)
	}
	// the refusal says which part is missing
	if err := requireRouteForRealTenants(ctx, classes{"ten_aa": standing.ClassReal}, []string{"ten_aa"}, why); err == nil || !strings.Contains(err.Error(), "appender") {
		t.Errorf("the reason: %v", err)
	}
}

// With neither bound set, nothing can be read and nothing can be shown to be synthetic: the real check refuses, naming the setting and no default.
func TestWithNoBoundTheRouteIsRequiredAndTheSettingIsNamed(t *testing.T) {
	e := Env{Getenv: func(string) string { return "" }}
	err := checkConfirmationRouteAtStart(context.Background(), e, map[string]*pgxpool.Pool{"ten_aa": nil}, "confirmations: "+EnvConfirmationTimeout+" missing")
	if !errors.Is(err, ErrConfirmationRouteRequired) || !strings.Contains(err.Error(), EnvConfirmationTimeout) {
		t.Fatalf("%v", err)
	}
}

type routeFakeConfirmations struct{ answer intake.Confirmation }

func (f routeFakeConfirmations) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return f.answer, nil
}

// A synthetic tenant on a core that has no route: a write that needs a confirmation is refused (an error, which Trust ends as UNKNOWN: no request, no grant); a write that needs none, and an answer
// that was already given or declined, pass untouched. With the route buildable nothing changes.
func TestWithoutTheRouteAWriteThatNeedsAConfirmationIsRefused(t *testing.T) {
	ctx := context.Background()
	pending := routeFakeConfirmations{intake.Confirmation{Status: intake.ConfirmationPending, NewRequest: &intake.RequestSpec{Requirement: "SELF", TTL: time.Minute}}}
	waiting := routeFakeConfirmations{intake.Confirmation{Status: intake.ConfirmationPending, RequestID: "cfr_Open01"}}
	none := routeFakeConfirmations{intake.Confirmation{Status: intake.ConfirmationNotRequired}}
	declined := routeFakeConfirmations{intake.Confirmation{Status: intake.ConfirmationDeclined, RequestID: "cfr_Open01"}}
	for name, tc := range map[string]struct {
		inner     intake.Confirmations
		buildable bool
		refused   bool
	}{
		"a request to open, no route":   {pending, false, true},
		"an open request, no route":     {waiting, false, true},
		"none needed, no route":         {none, false, false},
		"a decline, no route":           {declined, false, false},
		"a request to open, with route": {pending, true, false},
		"an open request, with route":   {waiting, true, false},
	} {
		got, err := routeGuardedConfirmations{inner: tc.inner, routeBuildable: tc.buildable}.Status(ctx, intake.AdmittedIntent{}, intake.FreshBinding{})
		if tc.refused != errors.Is(err, ErrConfirmationRouteNotBuilt) {
			t.Errorf("%s: %v", name, err)
		}
		if tc.refused && got.NewRequest != nil {
			t.Errorf("%s: a request was handed on", name)
		}
	}
}

// withNoRouteStart is the stand-in of the A2136 start-up check for the compositions whose pools are lazy and cannot answer a class read (as noStandingStart is for A1787); a test that gives its own check keeps it.
func withNoRouteStart(d composeDeps) composeDeps {
	if d.RouteStart == nil {
		d.RouteStart = func(context.Context, Env, map[string]*pgxpool.Pool, string) error { return nil }
	}
	return d
}

// A2136 in the composition: with Trust's logins and no route (its bound unset), the start-up check is asked, is told which part is missing, and its refusal stops the core. With the route built, it is not asked.
func TestARouteThatIsNotBuiltIsAskedAboutAtStartAndItsRefusalStopsTheCore(t *testing.T) {
	var asked []string
	d := mcDeps(&loaded{}, &mcCalls{})
	d.RouteStart = func(_ context.Context, _ Env, logins map[string]*pgxpool.Pool, why string) error {
		if len(logins) == 0 {
			t.Error("the check was given no logins")
		}
		asked = append(asked, why)
		return ErrConfirmationRouteRequired
	}
	if _, _, _, err := mcBuild(t, mcEnv(t), d); !errors.Is(err, ErrConfirmationRouteRequired) {
		t.Fatalf("the core started with no route: %v", err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0], EnvConfirmationTimeout) {
		t.Fatalf("asked %v, want once, naming the missing setting", asked)
	}
	// with the route's settings given the route is built and the check is not asked
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	e := mcEnv(t)
	e[EnvTrustKeyDir], e[EnvTrustKeyMaxActive], e[EnvConfirmationTimeout] = keys, "2", "1000"
	asked = nil
	if _, _, closer, err := mcBuild(t, e, d); err != nil {
		t.Fatalf("with the route built: %v", err)
	} else {
		defer closer()
	}
	if len(asked) != 0 {
		t.Fatalf("asked %v although the route is built", asked)
	}
}

func TestTheRouteIsBuildableOnlyWithItsBoundAndTheTrustKeySettings(t *testing.T) {
	full := map[string]string{EnvConfirmationTimeout: "1000", EnvTrustKeyDir: "/k", EnvTrustKeyMaxActive: "2"}
	if !confirmationRouteBuildable(Env{Getenv: func(n string) string { return full[n] }}) {
		t.Fatal("not buildable with every setting")
	}
	for drop := range full {
		part := map[string]string{}
		for k, v := range full {
			if k != drop {
				part[k] = v
			}
		}
		if confirmationRouteBuildable(Env{Getenv: func(n string) string { return part[n] }}) {
			t.Errorf("buildable without %s", drop)
		}
	}
}

// A2136 in the decision wiring: the Confirmations the Trust path gets is the guarded one, and it knows whether the route's settings are given. Without them the guard refuses a write that needs a
// confirmation; with them it passes it on.
func TestTheDecisionWiringGuardsConfirmationsByTheRoutesSettings(t *testing.T) {
	keys := t.TempDir()
	writeKey(t, keys, "core-trust.ed25519.1.key", aSeed, 0o400)
	for name, tc := range map[string]struct {
		over      map[string]string
		buildable bool
	}{
		"no route settings":   {nil, false},
		"every route setting": {map[string]string{EnvConfirmationTimeout: "1000", EnvTrustKeyDir: keys, EnvTrustKeyMaxActive: "2"}, true},
	} {
		in := decInputsWithStores(t, tc.over)
		in.ConfirmationTTLCeiling, in.PlanTextMaxBytes = 7*time.Minute, 256
		p, err := buildDecisions(in)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		g, ok := p.Confirmations.(routeGuardedConfirmations)
		if !ok || g.routeBuildable != tc.buildable {
			t.Errorf("%s: %T %+v, want a guard with routeBuildable %v", name, p.Confirmations, g, tc.buildable)
		}
	}
}
