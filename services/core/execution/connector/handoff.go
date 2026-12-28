package connector

import "time"

// HandoffCommand is the one connector command that may dispatch on a handoff qualification (EXE-18). Any other command keeps the tier rule, whatever a pack, a plan step or a Decision calls it.
const HandoffCommand = "deliver_handoff"

// GateHandoff decides whether a handoff may be sent through a connector (A1880 as corrected by A1889). The tier plays no part, so a target with no dedup window can still take a handoff; what
// counts is what the signed record of this connector and command says: every safety check passed, and the delivery can be verified independently. Anything less is no send, with no fallback.
//
// GateHandoff ignores q.Tier on purpose (A1889): a failed safety check forces tier C and a false SafetyChecksPassed, so the tier adds nothing a handoff may rely on. Do not add the tier check back, and do not
// drop the SafetyChecksPassed or the VerifiedIndependently test thinking the tier covers them (EL P2 on noema#1705).
func GateHandoff(q *Qualification, now time.Time) Verdict {
	switch {
	case q == nil:
		return Verdict{Action: ActionWorkOrder, Reason: ReasonMissing}
	case !now.Before(q.ExpiresAt):
		return Verdict{Action: ActionWorkOrder, Reason: ReasonExpired}
	case !q.SafetyChecksPassed || !q.VerifiedIndependently:
		return Verdict{Action: ActionWorkOrder, Reason: ReasonHandoffUnqualified}
	}
	return Verdict{Action: ActionDispatch}
}

// ProvesAbsence says whether the connector's "not found" is proof that nothing was written (A1872, A1900). It is false for no record, an expired one, or one that lists NO_AUTHORITATIVE_ABSENCE:
// then "not found" means not yet known, and nothing is sent again on it.
func (q *Qualification) ProvesAbsence(now time.Time) bool {
	return q != nil && q.AbsenceProvable && now.Before(q.ExpiresAt)
}
