package intake

import "context"

// The facts Trust puts into the plan request of a declared handoff step (EXE-18; REQ-TRU-010, A1853). They say which decision could not act, why, what is unresolved, which sealed evidence it read and
// which target it is about, and nothing else: no owner, queue, priority, clock, amount or text. They come from the Record and the admitted intent only, so a value of the same name that a caller gave is
// replaced, and one that cannot be given in the contract's form is left out, which makes the plan not plannable.
const (
	HandoffRefFact        = "handoff_ref"
	HandoffDecisionFact   = "decision_ref"
	HandoffReasonFact     = "handoff_reason"
	HandoffUnresolvedFact = "handoff_unresolved"
	HandoffEvidenceFact   = "handoff_evidence_refs"
	HandoffTargetFact     = "handoff_target"
)

// Red: nothing is a handoff step yet, so every stop applies to it.
func (e *evaluation) handoffStep(context.Context) (*RecordedDisposition, error) { return nil, nil }

func (e *evaluation) withHandoffFacts(facts map[string]string) map[string]string { return facts }

func maskedTarget(string) (string, bool) { return "", false }
