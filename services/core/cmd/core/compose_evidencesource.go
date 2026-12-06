package main

import (
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
)

// The settings of the Evidence adapter's read side: the stand-in the evidence is read from (A935). All four are required together, with no default (AGENT-16).
const (
	EnvStandinURL              = "NOEMA_STANDIN_URL"
	EnvStandinTenantID         = "NOEMA_STANDIN_TENANT_ID"
	EnvStandinRuntimeTokenFile = "NOEMA_STANDIN_RUNTIME_TOKEN_FILE"
	EnvStandinPrincipalKeyFile = "NOEMA_STANDIN_PRINCIPAL_KEY_FILE"
)

// standinSource is the stand-in client and the tenant it serves.
type standinSource struct {
	Client   *synthetic_tushe.StandinClient
	TenantID string
}

// buildStandinSource builds the stand-in client from its four settings. With none of them it returns no source, no gap names and no error ("the evidence adapter is not configured": /readyz
// names the gap). With some but not all it returns the names of the missing settings. A setting that cannot be applied is an error that names it. Nothing is dialled here.
func buildStandinSource(env Env, now func() time.Time) (*standinSource, []string, error) {
	names := []string{EnvStandinURL, EnvStandinTenantID, EnvStandinRuntimeTokenFile, EnvStandinPrincipalKeyFile}
	var given, gaps []string
	for _, n := range names {
		if env.Getenv(n) == "" {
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
	tenant := env.Getenv(EnvStandinTenantID)
	if !standinTenantRe.MatchString(tenant) {
		return nil, nil, fmt.Errorf("cmd/core: %s is not a tenant identifier", EnvStandinTenantID)
	}
	c, err := synthetic_tushe.NewStandinClient(synthetic_tushe.StandinOptions{
		BaseURL: env.Getenv(EnvStandinURL), TokenFile: env.Getenv(EnvStandinRuntimeTokenFile), PrincipalKeyFile: env.Getenv(EnvStandinPrincipalKeyFile), Now: now,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the stand-in settings cannot be applied (%s, %s, %s): %w", EnvStandinURL, EnvStandinRuntimeTokenFile, EnvStandinPrincipalKeyFile, err)
	}
	return &standinSource{Client: c, TenantID: tenant}, nil, nil
}

var standinTenantRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)
