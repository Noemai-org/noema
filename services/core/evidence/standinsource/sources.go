package standinsource

// The three sources of the Evidence adapter's read, taken from the pack's evidence-source descriptors by the role settings (A1000; INV-14; SoT 14: nothing about a source comes from adapter
// code). The core names no role and no id: each is an opaque pack id given by a deployment setting.

import (
	"errors"

	"github.com/Noemai-org/noema/services/core/evidence/portread"
)

// Roles are the five deployment settings of A1000, as opaque strings.
type Roles struct {
	TransactionSlot, ResourceKind string
	Ledger, Switch, Destination   string // pack ids of evidence sources
}

// Names of the settings, for the errors: an error names the setting and never its value. They are the cmd/core setting names.
const (
	NameLedger      = "NOEMA_EVIDENCE_SOURCE_LEDGER"
	NameSwitch      = "NOEMA_EVIDENCE_SOURCE_SWITCH"
	NameDestination = "NOEMA_EVIDENCE_SOURCE_DESTINATION"
)

// SourcesFor returns the sources of the three roles, each from the descriptor its id names, with the resource kind of the roles. An unknown id, a descriptor that is not for exactly one fact,
// or a freshness limit that is not positive is an error that names the setting and never the value.
func SourcesFor(pack []byte, r Roles) (portread.Sources, error) {
	return portread.Sources{}, errors.New("standinsource: the evidence sources are not built")
}
