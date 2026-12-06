// Package standinsource builds the stand-in read source of the Evidence adapter from its four required settings (A935, A949). Read-only; no default.
package standinsource

import (
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
)

// The settings of the Evidence adapter's read side: the stand-in the evidence is read from (A935). All four are required together, with no default (AGENT-16).
const (
	EnvURL              = "NOEMA_STANDIN_URL"
	EnvTenantID         = "NOEMA_STANDIN_TENANT_ID"
	EnvRuntimeTokenFile = "NOEMA_STANDIN_RUNTIME_TOKEN_FILE"
	EnvPrincipalKeyFile = "NOEMA_STANDIN_PRINCIPAL_KEY_FILE"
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

var tenantRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
