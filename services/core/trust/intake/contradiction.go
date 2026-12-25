package intake

import (
	"context"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// contradictsPriorTurn is the flag of a message that gives another value to something the person said before (PERD 20.3: "New version; re-resolve"; PUS-08, EC-C01). Understanding raises it.
const contradictsPriorTurn = "CONTRADICTS_PRIOR_TURN"

// reresolved is the "re-resolve" of a contradiction (INP-01; REQ-INT-004, INV-06): the new version already supersedes the old, so when nothing else of it is open the flag is answered by Trust ranking
// the candidates again for it (t7Resolved), which then lets the reference stand or asks about it. It gives false, and the flag stays a material ambiguity, when anything else is open or when no
// candidates can be ranked for the intent.
func (e *evaluation) reresolved(ctx context.Context) (decide.StepResult, bool) {
	flags := e.intent.View.MaterialFlags
	if len(flags) != 1 || flags[0] != contradictsPriorTurn {
		return decide.StepResult{}, false
	}
	rr, ok := e.svc.Ports.Candidates.(ResolvedRanker)
	if !ok || e.intent.TargetRef == "" {
		return decide.StepResult{}, false
	}
	view := e.intent.View
	view.MaterialFlags = nil
	if _, ok := decide.Admit(view).Resolved(); !ok {
		return decide.StepResult{}, false
	}
	flagged := e.intent
	held := *e.intent
	held.View = view
	e.intent = &held
	res, ranked := e.t7Ranked(ctx, rr)
	if !ranked {
		e.intent = flagged
		return decide.StepResult{}, false
	}
	return res, true
}
