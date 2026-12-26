package bridge

import "github.com/Noemai-org/noema/services/core/execution/controller"

// Site is the build site of the Execution side's two ports of one target system (A707, interim, relayed; REQ-EXE-003, REQ-EXE-006; INV-03, INV-14). Its methods name only controller types, so
// whoever uses it (cmd/core, which may not import adapters) never has to name an adapter. Each call gives the Dispatcher or the Revalidator over the SAME client, so E7 reads and E9 writes reach
// one target; a site with no client gives an error and nothing (INV-03: no client, no call). execution/casesource builds the production one.
type Site interface {
	Dispatcher() (controller.Dispatcher, error)
	Revalidator() (controller.Revalidator, error)
}
