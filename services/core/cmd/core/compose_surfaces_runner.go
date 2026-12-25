package main

import (
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/explanation/factsource/rowreader"
	"log/slog"
	"strings"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

// buildSurfaceRunner builds the write runner of the Input Gateway (STM-01 surfaces; REQ-STM-001, REQ-EXE-001; INV-03, INV-30; A204): the real transition table, the ports of the
// composition and the write ports, with the adopted recovery budget of PERD v1.23 (PERDMaxDispatchesPerKey; no number of this file's own, AGENT-16). A port that is missing is a gap,
// not an error: the runner is nil and nothing is half built. Only a table that cannot load is an error.
func buildSurfaceRunner(c Components, wp orchestrator.WritePorts) (*orchestrator.WriteRunner, error) {
	tab, err := orchestrator.LoadTable()
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the transition table: %w", err)
	}
	c.Ports.Evidence = namesNoTarget(c.Ports.Evidence)
	r, err := orchestrator.NewWriteRunner(&orchestrator.Machine{Table: tab}, c.Ports, wp, orchestrator.WriteConfig{MaxDispatchesPerKey: orchestrator.PERDMaxDispatchesPerKey})
	if errors.Is(err, orchestrator.ErrNotWired) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the write runner: %w", err)
	}
	if c.Escalation != nil && c.EscalationQueues != nil {
		r.WithEscalation(c.Escalation).WithEscalationQueues(c.EscalationQueues) // A1255: an ESCALATE starts the escalation workflow with the pack's queue
	}
	return r, nil
}

// surfaceRunFailed is the failure report of the investigation workers: the investigation id and the class of the error, never its text, which can hold request data (AGENT-13).
func surfaceRunFailed(l *slog.Logger) func(string, error) {
	return func(investigationID string, err error) {
		if l == nil {
			return
		}
		layers, leaf := errorLayers(err)
		l.Error("investigation run failed", "investigation_id", investigationID, "error_class", fmt.Sprintf("%T", err), "error_layers", layers, "error_leaf_class", leaf, "error_sentinel", runSentinelName(err))
	}
}

// orchestratorSentinels are the orchestrator's own errors: package constants, so their names carry no request data (AGENT-13). A run that fails bare, with no wrapping layer, is otherwise known only by its class.
var orchestratorSentinels = []struct {
	name string
	err  error
}{
	{"ErrEscalationNoQueue", orchestrator.ErrEscalationNoQueue}, {"ErrEscalationNotOwn", orchestrator.ErrEscalationNotOwn},
	{"ErrStaleVersion", orchestrator.ErrStaleVersion}, {"ErrGuardRefused", orchestrator.ErrGuardRefused}, {"ErrNoTable", orchestrator.ErrNoTable},
	{"ErrNotWired", orchestrator.ErrNotWired}, {"ErrNotBound", orchestrator.ErrNotBound}, {"ErrNoSession", orchestrator.ErrNoSession}, {"ErrBadTurn", orchestrator.ErrBadTurn},
	{"ErrNoInputReceived", orchestrator.ErrNoInputReceived}, {"ErrRecordFailed", orchestrator.ErrRecordFailed}, {"ErrBadPortAnswer", orchestrator.ErrBadPortAnswer},
	{"ErrRecoveryBudgetSpent", orchestrator.ErrRecoveryBudgetSpent}, {"ErrOutcomeUnknown", orchestrator.ErrOutcomeUnknown}, {"ErrCompensated", orchestrator.ErrCompensated},
	{"ErrNoGrant", orchestrator.ErrNoGrant}, {"ErrNotResumable", orchestrator.ErrNotResumable}, {"ErrNotARead", orchestrator.ErrNotARead}, {"ErrNoTarget", orchestrator.ErrNoTarget},
	// The explanation's fact source (gw1-run-21): which rows it could not agree on, by a fixed word. Its causes are listed before the generic ErrRead, which wraps them.
	{"EXPLAIN_NO_VERDICT", rowreader.ErrNoVerdict}, {"EXPLAIN_LOCALE", rowreader.ErrLocale}, {"EXPLAIN_MISMATCH", rowreader.ErrMismatch}, {"EXPLAIN_AMBIGUOUS", rowreader.ErrAmbiguous},
	{"EXPLAIN_NO_CLASSIFICATION", rowreader.ErrNoClassification}, {"EXPLAIN_NOT_FOUND", rowreader.ErrNotFound}, {"EXPLAIN_STORE", rowreader.ErrStore}, {"EXPLAIN_NO_LOGIN", rowreader.ErrNoLogin},
	{"EXPLAIN_BAD_REQUEST", rowreader.ErrBadRequest}, {"EXPLAIN_CONFIG", rowreader.ErrConfig}, {"EXPLAIN_READ", rowreader.ErrRead},
}

// runSentinelName is the name of the first orchestrator sentinel the error wraps, or "none".
func runSentinelName(err error) string {
	for _, s := range orchestratorSentinels {
		if errors.Is(err, s.err) {
			return s.name
		}
	}
	return "none"
}

// errorLayers is where a run failed, with no request data in it: the static text each wrapping layer added (its message without the inner error's), outermost first, and the class of the
// innermost error, whose own text is never kept (AGENT-13). A layer that wraps several errors is followed through its first.
func errorLayers(err error) (layers, leafClass string) {
	var out []string
	for err != nil {
		inner := errors.Unwrap(err)
		if inner == nil {
			if multi, ok := err.(interface{ Unwrap() []error }); ok && len(multi.Unwrap()) > 0 {
				inner = multi.Unwrap()[0]
			}
		}
		if inner == nil {
			return strings.Join(out, " | "), fmt.Sprintf("%T", err)
		}
		own := strings.TrimSuffix(err.Error(), inner.Error())
		if own == err.Error() { // the layer's message does not end with the inner one (a joined or reworded error): its text is not safe to cut
			own = fmt.Sprintf("%T", err)
		}
		out = append(out, strings.TrimSpace(own))
		err = inner
	}
	return strings.Join(out, " | "), ""
}
