package main

// A1195 (the condition on A1174's readings): the explanation locale is the tenant's bound locale, and a tenant with no bound locale gets no explanation: a named refusal, never a default.
// REQ-TRU-016, REQ-CTX, REQ-EXP; INV-12 (the tenant is the session's), INV-16. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

const (
	locHash = "sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
)

var _ rowreader.Locales = tenantLocales{}

func localeSet(t *testing.T, locale string, declared ...string) packset.Set {
	t.Helper()
	b := []packset.Binding{{Ref: "va@1", ManifestSHA256: locHash, Locale: locale}}
	s, err := packset.Resolve(b, []packset.Verified{{Ref: "va@1", ManifestSHA256: locHash, Locales: declared}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAnExplanationIsInTheLocaleTheTenantIsBoundTo(t *testing.T) { // REQ-TRU-016, INV-12
	l := newTenantLocales(map[string]packset.Set{"ten_aa": localeSet(t, "yo", "en-NG", "yo"), "ten_bb": localeSet(t, "en-NG", "en-NG")})
	for tenant, want := range map[string]string{"ten_aa": "yo", "ten_bb": "en-NG"} {
		got, err := l.Locale(context.Background(), explanation.Subject{TenantID: tenant, PrincipalID: "prn_synthetic"}, "corr_synthetic")
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", tenant, got, err, want)
		}
	}
}

func TestATenantWithNoBoundLocaleGetsNoExplanationAndNoDefault(t *testing.T) { // A1195
	cases := map[string]map[string]packset.Set{
		"bound with no locale (the three-argument bind)": {"ten_aa": localeSet(t, "", "en-NG")},
		"no set for the tenant":                          {"ten_bb": localeSet(t, "yo", "yo")},
		"no sets at all (a nil map)":                     nil,
		"no sets at all (an empty map)":                  {},
	}
	for name, sets := range cases {
		got, err := newTenantLocales(sets).Locale(context.Background(), explanation.Subject{TenantID: "ten_aa"}, "corr_synthetic")
		if !errors.Is(err, errNoTenantLocale) || got != "" {
			t.Errorf("%s: %q, %v; want errNoTenantLocale and no locale", name, got, err)
		}
	}
}

func TestTheRefusalNamesNoTenantAndNoLocale(t *testing.T) { // AGENT-13
	_, err := newTenantLocales(nil).Locale(context.Background(), explanation.Subject{TenantID: "ten_secretname"}, "corr_synthetic")
	if err == nil || err.Error() != errNoTenantLocale.Error() {
		t.Fatalf("err %v; want the fixed text of errNoTenantLocale", err)
	}
}
