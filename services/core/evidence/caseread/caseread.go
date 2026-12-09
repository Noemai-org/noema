// Package caseread is Outcome's read-only view of the case system: it implements verifier.CaseReader over the case adapter's find, and builds that view from the two case settings
// (A1047; REQ-VER-001, REQ-EXE-003; INV-04, INV-14, AGENT-13, AGENT-16). It lives under evidence because the case adapter is one that only execution and evidence may import (A949):
// the verifier itself never imports it. It has no write method and no retry; the verifier's budget decides what is read again.
package caseread

import (
	"context"
	"errors"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// The settings are the case Site's (A1047): the same two, no default.
const (
	EnvURL              = "NOEMA_CASE_URL"
	EnvRuntimeTokenFile = "NOEMA_CASE_RUNTIME_TOKEN_FILE"
)

var errNotBuilt = errors.New("caseread: not built")

// Reader implements verifier.CaseReader over the case adapter.
type Reader struct {
	Cases adapters.Case
}

var _ verifier.CaseReader = Reader{}

// FindCases implements verifier.CaseReader.
func (r Reader) FindCases(context.Context, verifier.CaseQuery) (verifier.CasePage, error) {
	return verifier.CasePage{}, errNotBuilt
}

// Build builds the reader from the two case settings.
func Build(func(string) string) (verifier.CaseReader, []string, error) {
	return nil, nil, errNotBuilt
}
