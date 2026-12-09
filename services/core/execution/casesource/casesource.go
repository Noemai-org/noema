// Package casesource builds the Execution side's case Site (the Dispatcher and the Revalidator over one client of the target case system) from its two required settings (A707, A949;
// REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-16). It is the builder cmd/core may not be: cmd/core never imports adapters (A949), so this package imports the client and hands
// cmd/core a bridge.Site that names only controller types. No default, nothing dialled here.
package casesource

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/bridge"
)

// The settings of the case Site (no ruling names them; the smallest set, in the pattern of the stand-in source, is an open point for the Architect). Both are required together, with no default (AGENT-16).
const (
	EnvURL              = "NOEMA_CASE_URL"
	EnvRuntimeTokenFile = "NOEMA_CASE_RUNTIME_TOKEN_FILE"
)

// Build builds the Site.
func Build(getenv func(string) string) (bridge.Site, []string, error) {
	return nil, nil, errors.New("casesource: not built")
}
