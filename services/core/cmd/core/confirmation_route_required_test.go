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

type fakeConfirmations struct{ answer intake.Confirmation }

func (f fakeConfirmations) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return f.answer, nil
}

// A synthetic tenant on a core that has no route: a write that needs a confirmation is refused (an error, which Trust ends as UNKNOWN: no request, no grant); a write that needs none, and an answer
// that was already given or declined, pass untouched. With the route buildable nothing changes.
func TestWithoutTheRouteAWriteThatNeedsAConfirmationIsRefused(t *testing.T) {
	ctx := context.Background()
	pending := fakeConfirmations{intake.Confirmation{Status: intake.ConfirmationPending, NewRequest: &intake.RequestSpec{Requirement: "SELF", TTL: time.Minute}}}
	waiting := fakeConfirmations{intake.Confirmation{Status: intake.ConfirmationPending, RequestID: "cfr_Open01"}}
	none := fakeConfirmations{intake.Confirmation{Status: intake.ConfirmationNotRequired}}
	declined := fakeConfirmations{intake.Confirmation{Status: intake.ConfirmationDeclined, RequestID: "cfr_Open01"}}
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
