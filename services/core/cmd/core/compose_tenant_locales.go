package main

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/explanation"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// errNoTenantLocale is the one refusal of a tenant with no bound locale. Its text names no tenant and no locale (AGENT-13).
var errNoTenantLocale = errors.New("cmd/core: the tenant has no bound locale, so there is no explanation")

// tenantLocales gives an explanation the locale its tenant is bound to (A1174, A1195), read from the tenant's pack set, which the bindings and the verified packs fixed when it was built. A tenant
// with no set, or whose bindings carry no locale (the three-argument bind), gets errNoTenantLocale: never a default, never another tenant's locale, never a pack's first locale. The tenant is the
// subject's, which the composition takes from the authenticated session (INV-12).
type tenantLocales struct{ sets map[string]packset.Set }

var _ rowreader.Locales = tenantLocales{}

func newTenantLocales(sets map[string]packset.Set) tenantLocales { return tenantLocales{sets: sets} }

// Locale returns the tenant's bound locale.
func (l tenantLocales) Locale(_ context.Context, s explanation.Subject, _ string) (string, error) {
	set, ok := l.sets[s.TenantID]
	if !ok || set.Locale() == "" {
		return "", errNoTenantLocale
	}
	return set.Locale(), nil
}
