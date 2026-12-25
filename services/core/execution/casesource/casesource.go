// Package casesource builds the Execution side's case Site (the Dispatcher and the Revalidator over one client of the target case system) from its two required settings (A707, A949;
// REQ-EXE-003, REQ-EXE-006, REQ-STM-001; INV-03, INV-14, AGENT-16). It is the builder cmd/core may not be: cmd/core never imports adapters (A949), so this package imports the client and hands
// cmd/core a bridge.Site that names only controller types. No default, nothing dialled here.
package casesource

import (
	"errors"
	"fmt"

	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// The settings of the case Site (no ruling names them; the smallest set, in the pattern of the stand-in source, is an open point for the Architect). Both are required together, with no default (AGENT-16).
const (
	EnvURL                = "NOEMA_CASE_URL"
	EnvExecutionTokenFile = "NOEMA_CASE_EXECUTION_TOKEN_FILE"
)

// Build builds the Site from its two settings and from what the served packs say about the system. With none of the settings it returns no Site, no gap names and no error (the composition names its
// own gap). With one it returns the name of the missing one. The packs are asked only once both settings are there. A setting that cannot be applied is an error that names the settings and quotes no
// URL, path or token (AGENT-13). Nothing is dialled here.
func Build(getenv func(string) string, clk clock.Clock, served func() (Served, error)) (bridge.Site, []string, error) {
	c, missing, err := client(getenv)
	if err != nil || c == nil {
		return nil, missing, err
	}
	if clk == nil || served == nil {
		return nil, nil, errors.New("casesource: the case site needs a clock and the served packs")
	}
	packs, err := served()
	if err != nil {
		return nil, nil, err
	}
	return Over(caseconnector.System{Case: c, Records: c, Clock: clk}, packs), nil, nil
}

// ReadBack builds the worker's case read-back (workflows.CaseReader) over the same case settings. With none of them it returns no reader and no error; with one, the missing name. Nothing is
// dialled here.
func ReadBack(getenv func(string) string) (workflows.CaseReader, []string, error) {
	c, missing, err := client(getenv)
	if err != nil || c == nil {
		return nil, missing, err
	}
	return bridge.CaseReadBack{Case: c}, nil, nil
}

// client is the one client of the case system, from its two settings: nil with the missing name, or with none when neither is set.
func client(getenv func(string) string) (*synthetic_tushe.CaseClient, []string, error) {
	url, token := getenv(EnvURL), getenv(EnvExecutionTokenFile)
	switch {
	case url == "" && token == "":
		return nil, nil, nil
	case url == "":
		return nil, []string{EnvURL}, nil
	case token == "":
		return nil, []string{EnvExecutionTokenFile}, nil
	}
	c, err := synthetic_tushe.NewCaseClient(url, token, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("casesource: the case settings cannot be applied (%s, %s)", EnvURL, EnvExecutionTokenFile)
	}
	return c, nil, nil
}
