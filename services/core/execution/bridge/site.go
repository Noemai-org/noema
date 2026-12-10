package bridge

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/ports"
)

// ErrNoClient is returned by a Site that has no connector: the Dispatcher and the Revalidator are never built half (INV-03: no client, no call).
var ErrNoClient = errors.New("bridge: the site has no connector")

// Site is the build site of the Execution side's two connector ports (A707, interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14). Its methods name only controller types, so whoever
// implements it (cmd/core, over a connector from the composition) never has to name an adapter. Each call gives the Dispatcher or the Revalidator over the SAME connector, so E7 reads and E9
// writes reach one target.
type Site interface {
	Dispatcher() (controller.Dispatcher, error)
	Revalidator() (controller.Revalidator, error)
}

// ConnectorSite is the production Site over one connector and the pack's bindings. With no Connector it builds nothing and returns ErrNoClient. With no Reader the Revalidator cannot be built
// either: a Dispatcher with no way to revalidate would write on a grant nobody re-read (INV-17).
type ConnectorSite struct {
	Bindings  ports.Bindings
	Connector ports.ActionConnector
	Reader    ports.TargetRecordReader
}

var _ Site = ConnectorSite{}

// Dispatcher implements Site.
func (s ConnectorSite) Dispatcher() (controller.Dispatcher, error) {
	if s.Connector == nil {
		return nil, ErrNoClient
	}
	return Dispatcher{Bindings: s.Bindings, Connector: s.Connector}, nil
}

// Revalidator implements Site.
func (s ConnectorSite) Revalidator() (controller.Revalidator, error) {
	if s.Reader == nil {
		return nil, ErrNoClient
	}
	return Revalidator{Bindings: s.Bindings, Reader: s.Reader}, nil
}
