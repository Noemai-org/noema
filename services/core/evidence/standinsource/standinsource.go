// Package standinsource builds the stand-in read source of the Evidence adapter from its four required settings (A935, A949). Read-only; no default.
package standinsource

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// The settings of the Evidence adapter's read side: the stand-in the evidence is read from (A935). All four are required together, with no default (AGENT-16).
const (
	EnvURL              = "NOEMA_STANDIN_URL"
	EnvTenantID         = "NOEMA_STANDIN_TENANT_ID"
	EnvRuntimeTokenFile = "NOEMA_STANDIN_RUNTIME_TOKEN_FILE" // #nosec G101 -- the name of an environment variable, not its value; no secret is held here
	EnvPrincipalKeyFile = "NOEMA_STANDIN_PRINCIPAL_KEY_FILE"
	// EnvTenantURLs is the list of (tenant, URL) pairs of a deployment with one stand-in per tenant (A1402; bench only): `tenant=url,tenant=url`. Absent, the single-tenant settings above apply as they
	// always did. Present, it replaces EnvURL and EnvTenantID; the two credential files stay required and are the same for every pair.
	EnvTenantURLs = "NOEMA_STANDIN_TENANT_URLS"
)

// Source is the stand-in client and the tenant it serves.
type Source struct {
	Client   *synthetic_tushe.StandinClient
	TenantID string
}

// Build builds the stand-in client from its four settings. With none of them it returns no source, no gap names and no error ("the evidence adapter is not configured": /readyz
// names the gap). With some but not all it returns the names of the missing settings. A setting that cannot be applied is an error that names it. Nothing is dialled here.
func Build(getenv func(string) string, now func() time.Time) (*Source, []string, error) {
	names := []string{EnvURL, EnvTenantID, EnvRuntimeTokenFile, EnvPrincipalKeyFile}
	var given, gaps []string
	for _, n := range names {
		if getenv(n) == "" {
			gaps = append(gaps, n)
		} else {
			given = append(given, n)
		}
	}
	if len(given) == 0 {
		return nil, nil, nil
	}
	if len(gaps) > 0 {
		return nil, gaps, nil
	}
	tenant := getenv(EnvTenantID)
	if !tenantRe.MatchString(tenant) {
		return nil, nil, fmt.Errorf("standinsource: %s is not a tenant identifier", EnvTenantID)
	}
	c, err := synthetic_tushe.NewStandinClient(synthetic_tushe.StandinOptions{
		BaseURL: getenv(EnvURL), TokenFile: getenv(EnvRuntimeTokenFile), PrincipalKeyFile: getenv(EnvPrincipalKeyFile), Now: now,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("standinsource: the stand-in settings cannot be applied (%s, %s, %s): %w", EnvURL, EnvRuntimeTokenFile, EnvPrincipalKeyFile, err)
	}
	return &Source{Client: c, TenantID: tenant}, nil, nil
}

// BuildAll is Build for a deployment that may serve several tenants from one stand-in each (A1402; INV-11). Without EnvTenantURLs it is the one source Build gives, or none. With it, one source per
// pair, in the order given, each with its own client over the same token and key files. A list that repeats a tenant, has an empty entry, a pair with no URL or a name that is not a tenant is an error
// that names the setting, never a value; a missing credential file setting is a named gap, as in Build.
func BuildAll(getenv func(string) string, now func() time.Time) ([]*Source, []string, error) {
	list := getenv(EnvTenantURLs)
	if list == "" {
		one, gaps, err := Build(getenv, now)
		if one == nil {
			return nil, gaps, err
		}
		return []*Source{one}, nil, nil
	}
	var gaps []string
	for _, n := range []string{EnvRuntimeTokenFile, EnvPrincipalKeyFile} {
		if getenv(n) == "" {
			gaps = append(gaps, n)
		}
	}
	if len(gaps) > 0 {
		return nil, gaps, nil
	}
	bad := fmt.Errorf("standinsource: %s is not a list of tenant=url pairs, each tenant once", EnvTenantURLs)
	var out []*Source
	seen := map[string]bool{}
	for _, entry := range strings.Split(list, ",") {
		tenant, url, ok := strings.Cut(strings.TrimSpace(entry), "=")
		if !ok || url == "" || !tenantRe.MatchString(tenant) || seen[tenant] {
			return nil, nil, bad
		}
		seen[tenant] = true
		c, err := synthetic_tushe.NewStandinClient(synthetic_tushe.StandinOptions{BaseURL: url, TokenFile: getenv(EnvRuntimeTokenFile), PrincipalKeyFile: getenv(EnvPrincipalKeyFile), Now: now})
		if err != nil {
			return nil, nil, fmt.Errorf("standinsource: a stand-in of %s cannot be applied (%s, %s, %s): %w", EnvTenantURLs, EnvTenantURLs, EnvRuntimeTokenFile, EnvPrincipalKeyFile, err)
		}
		out = append(out, &Source{Client: c, TenantID: tenant})
	}
	return out, nil, nil
}

var tenantRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// CandidateSearch is the stand-in's role-keyed candidate search (sourceread.Searcher; A1108, PCK-07 B3): the composition hands it to the candidates reader, so cmd/core imports no connector.
func (s *Source) CandidateSearch() sourceread.Searcher {
	return synthetic_tushe.CandidateSource{Transactions: s.Client}
}
