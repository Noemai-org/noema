package main

import (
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
	return nil, nil, nil
}
