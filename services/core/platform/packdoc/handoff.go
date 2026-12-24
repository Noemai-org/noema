package packdoc

import "errors"

// HandoffStep is one step of a pack's handoff, with the archetype the pack binds its capability to.
type HandoffStep struct{ CapabilityID, Archetype string }

// Handoff is the handoff a pack declares.
type Handoff struct {
	Steps                []HandoffStep
	Console, Connector   bool
	DestinationHasStatus bool
	TerminalStatuses     []string
}

// HandoffOf is not built yet: it has the signature its tests call.
func HandoffOf([]byte) (*Handoff, error) { return nil, errors.New("packdoc: not built") }
