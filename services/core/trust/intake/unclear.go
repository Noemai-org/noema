package intake

import "github.com/Noemai-org/noema/services/core/trust/reconcile"

// unclear reports one of the five states in which nobody can say what happened (A1974; REQ-RES-001, INV-20): the matter goes to a person. The pack may map such a state to a reason of its own; with
// none the handoff has Trust's own reason, so a state the pack forgot is handed off and not left with no answer. A partial state and a value that is no state are neither: they still fail closed.
func unclear(c reconcile.Classification) bool {
	switch c {
	case reconcile.ExecutionOutcomeUnknown, reconcile.ContradictoryState, reconcile.PossibleDuplicate, reconcile.InsufficientEvidence, reconcile.EventOrderUncertain:
		return true
	}
	return false
}
