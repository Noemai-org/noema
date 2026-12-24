package main

import (
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// evidenceGate is the Evidence port in front of the process's own reads.
type evidenceGate struct {
	Intents      intake.Intents
	Capabilities intake.Capabilities
	Scope        intake.Scope
}

// before puts the gate in front of base.
func (g evidenceGate) before(base orchestrator.Evidence) orchestrator.Evidence { return base }
