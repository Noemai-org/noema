package main

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	interpreterport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/interpreter"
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

// reportStalledTurns makes the Interpreter port say, once per turn that needs the user, which required slots of which node are not resolved and how many ambiguity flags there are: slot and node names
// from the pack and a count, never a value (A1401, AGENT-13). It changes no answer. A nil logger, or an Interpreter that is not the port, is left as it is.
func reportStalledTurns(i orchestrator.Interpreter, l *slog.Logger) orchestrator.Interpreter {
	p, ok := i.(*interpreterport.Port)
	if !ok || l == nil {
		return i
	}
	return p.WithStalled(func(node string, unresolved []string, flags int) {
		l.Info("turn needs the user", "intent_node", node, "unresolved_slots", strings.Join(unresolved, ","), "ambiguity_flags", flags)
	})
}

// reportCandidateReads says, once per candidate read, what it asked and got (A1401): the resource kind, each filter as name:shape (its kind, a text's word count, a window's width in minutes; A1443), the number of candidates and the class of an error, never a value of
// the request or of a candidate. A nil logger gives no report.
func reportCandidateReads(l *slog.Logger) func(kind string, filters []string, candidates int, err error) {
	if l == nil {
		return nil
	}
	return func(kind string, filters []string, candidates int, err error) {
		class := "none"
		if err != nil {
			class = fmt.Sprintf("%T", err)
		}
		l.Info("candidate read", "resource_kind", kind, "filters", strings.Join(filters, ","), "candidates", candidates, "error_class", class)
	}
}
