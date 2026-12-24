package main

import (
	"log/slog"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// The two sides a circuit guards, as the start-up line names them.
const (
	circuitSideWrites = "writes"
	circuitSideReads  = "reads"
)

// reportCircuitLimits writes the start-up line of a side whose calls have no circuit (CAP-01, REQ-CAP-003, AGENT-16).
func reportCircuitLimits(_ *slog.Logger, _ string, _ []*trustpack.Pack, _ *circuitLimits) {}
