// Package casesource builds the Execution side's case Site (the Dispatcher and the Revalidator over one client of the target case system) from its two required settings (A707, A949;
// REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-16). It is the builder cmd/core may not be: cmd/core never imports adapters (A949), so this package imports the client and hands
// cmd/core a bridge.Site that names only controller types. No default, nothing dialled here.
package casesource

import (
	"fmt"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/ports"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// The settings of the case Site (no ruling names them; the smallest set, in the pattern of the stand-in source, is an open point for the Architect). Both are required together, with no default (AGENT-16).
const (
	EnvURL              = "NOEMA_CASE_URL"
	EnvRuntimeTokenFile = "NOEMA_CASE_RUNTIME_TOKEN_FILE"
)

// Bindings is the binding of the pack's capability ids to the four archetypes that the case Site dispatches by. It is the fixture binding until the pack carries it (pack.v3, IL's #1467); the
// composition reads the route capability from it so no capability id is named in cmd/core (A1071, INV-14).
func Bindings() ports.Bindings { return synthetic_tushe.FixtureBindings() }

// Build builds the Site from its two settings. With none of them it returns no Site, no gap names and no error (the composition names its own gap). With one it returns the name of the
// missing one. A setting that cannot be applied is an error that names the settings and quotes no URL, path or token (AGENT-13). Nothing is dialled here.
func Build(getenv func(string) string) (bridge.Site, []string, error) {
	url, token := getenv(EnvURL), getenv(EnvRuntimeTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvRuntimeTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("casesource: the case settings cannot be applied (%s, %s)", EnvURL, EnvRuntimeTokenFile)
	}
	conn := synthetic_tushe.CaseConnector{Case: c}
	return bridge.ConnectorSite{Bindings: Bindings(), Connector: conn, Reader: conn}, nil, nil
}

// ReadBack builds the worker's case read-back (workflows.CaseReader) over the same case settings. With none of them it returns no reader and no error; with one, the missing name. Nothing is
// dialled here.
func ReadBack(getenv func(string) string) (workflows.CaseReader, []string, error) {
	url, token := getenv(EnvURL), getenv(EnvRuntimeTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvRuntimeTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("casesource: the case settings cannot be applied (%s, %s)", EnvURL, EnvRuntimeTokenFile)
	}
	return bridge.KeyReadBack{Reader: synthetic_tushe.CaseConnector{Case: c}}, nil, nil
}
