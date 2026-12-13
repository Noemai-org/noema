package main

import (
	"log/slog"
	"strings"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
)

// reportUnrecordedDecisions makes the Trust port say, once per decision the intake did not record (UNKNOWN, a REJECT before T13), where the evaluation stopped: the outcome, the last gate
// step and the intake error class that failed it, and the reason codes. All are a fixed vocabulary, never a value or error text (AGENT-13). It changes no decision (A1264, A1257b).
// A nil logger, or a Trust that is not the port, is left as it is.
func reportUnrecordedDecisions(t orchestrator.Trust, l *slog.Logger) orchestrator.Trust {
	p, ok := t.(trustport.Port)
	if !ok || l == nil {
		return t
	}
	p.Stopped = func(outcome, stoppedAt string, reasons []string) {
		l.Warn("trust decision not recorded", "outcome", outcome, "stopped_at", stoppedAt, "reasons", strings.Join(reasons, ","))
	}
	return p
}
