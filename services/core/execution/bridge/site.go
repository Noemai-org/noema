package bridge

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/adapters"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// ErrNoClient is returned by a Site that has no client of the case system: the Dispatcher and the Revalidator are never built half (INV-03: no client, no call).
var ErrNoClient = errors.New("bridge: the site has no client of the case system")

// Site is the build site of the Execution side's two case ports (A707, interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14). Its methods name only controller types, so
// whoever implements it (cmd/core, over a client from the composition, which may not import adapters) never has to name an adapter. Each call gives the Dispatcher or the Revalidator
// over the SAME client, so E7 reads and E9 writes reach one target.
type Site interface {
	Dispatcher() (controller.Dispatcher, error)
	Revalidator() (controller.Revalidator, error)
}

// CaseSite is the production Site over one client of mock-case: the case adapter and, optionally, the records half (evidence and complaint). With no Case it builds nothing and
// returns ErrNoClient. With no Records the two append-only capabilities have no mapping, as CaseDispatcher and CaseRevalidator already say.
type CaseSite struct {
	Case    adapters.Case
	Records adapters.CaseRecords
}

var _ Site = CaseSite{}

// Dispatcher implements Site.
func (s CaseSite) Dispatcher() (controller.Dispatcher, error) {
	if s.Case == nil {
		return nil, ErrNoClient
	}
	return CaseDispatcher{Case: s.Case, Records: s.Records}, nil
}

// Revalidator implements Site.
func (s CaseSite) Revalidator() (controller.Revalidator, error) {
	if s.Case == nil {
		return nil, ErrNoClient
	}
	return CaseRevalidator{Case: s.Case, Records: s.Records}, nil
}
