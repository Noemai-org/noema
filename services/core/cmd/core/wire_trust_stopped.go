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
	p.Stopped = func(outcome, stoppedAt string, reasons []string, cause error) {
		logUnrecorded(l, outcome, stoppedAt, reasons, cause)
	}
	return p
}

// logUnrecorded is the one line, with the error described by errorLayers (the static text of each wrapping layer and the error's type, never its message; A1310).
func logUnrecorded(l *slog.Logger, outcome, stoppedAt string, reasons []string, cause error) {
	layers, leaf := errorLayers(cause)
	l.Warn("trust decision not recorded", "outcome", outcome, "stopped_at", stoppedAt, "reasons", strings.Join(reasons, ","), "error_layers", layers, "error_leaf_class", leaf)
}

// routeStopped is the same report for a step decision of the escalation that was not recorded (A1310); a nil logger reports nothing.
func routeStopped(l *slog.Logger) func(outcome, stoppedAt string, reasons []string, cause error) {
	if l == nil {
		return nil
	}
	return func(outcome, stoppedAt string, reasons []string, cause error) {
		logUnrecorded(l, outcome, stoppedAt, reasons, cause)
	}
}
