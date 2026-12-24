package reconcile

import "sort"

// REC-14, A1974 (REQ-RES-001; INV-04, INV-20): a REQUIRED fact whose own status is CONTRADICTORY stops a settled answer. Its layer says the sources behind that one fact disagree, so the KNOWN facts
// beside it cannot settle the question, and the rules, which read KNOWN facts, cannot see it. The answer is then the rule set's fallback, as for a disagreement inside its window (A659): it is
// never CONTRADICTORY_STATE, because one fact names no pair to freeze on.

// saysTheStateIsOpen reports a classification that already leaves the question open. Any other one is an answer, or looks like one to the step that reads it (a pending completion goes on).
func saysTheStateIsOpen(c Classification) bool {
	switch c {
	case ContradictoryState, PossibleDuplicate, Partial, ExecutionOutcomeUnknown, EventOrderUncertain, InsufficientEvidence:
		return true
	}
	return false
}

// contradicted is the ids of the required facts that are CONTRADICTORY, in order.
func contradicted(items []Evidence) []string {
	var ids []string
	for _, it := range items {
		if it.Required && it.Status == Contradictory {
			ids = append(ids, it.ID)
		}
	}
	sort.Strings(ids)
	return ids
}
