package casesource

import (
	"github.com/Noemai-org/noema/services/core/adapters/caseconnector"
	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/execution/bridge"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// Served is what the served packs say about the case system (EXE-16; REQ-EXE-011; INV-14). The bindings are not used yet: the site is still the per-capability one.
type Served struct {
	Bindings *binding.Table
	Finished func(capabilityID string) packdoc.FinishedStatuses
}

// ErrNoClient is returned by a Site with no client of the case system (INV-03: no client, no call).
var ErrNoClient = bridge.ErrNoClient

// Site is the site of one case system.
type Site struct {
	bridge.CaseSite
	finished func(capabilityID string) packdoc.FinishedStatuses
}

// Over is the site of a case system the caller holds the client of.
func Over(system caseconnector.System, served Served) Site {
	return Site{CaseSite: bridge.CaseSite{Case: system.Case, Records: system.Records}, finished: served.Finished}
}

// Revalidator implements bridge.Site.
func (s Site) Revalidator() (controller.Revalidator, error) {
	r, err := s.CaseSite.Revalidator()
	if c, ok := r.(bridge.CaseRevalidator); ok && err == nil {
		c.Finished = s.finished
		return c, nil
	}
	return r, err
}
