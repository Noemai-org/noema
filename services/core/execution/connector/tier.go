package connector

import "time"

// Tier is a connector's qualified tier for one command: A is the best (autonomous), C the worst (never dispatches).
type Tier string

const (
	TierA Tier = "A"
	TierB Tier = "B"
	TierC Tier = "C"
)

// Need is what the decision requires of the connector: an autonomous write, or a write after a recorded approval.
type Need string

const (
	NeedAutonomous Need = "AUTONOMOUS"
	NeedApproved   Need = "APPROVED"
)

// Qualification is the signed record of a connector for one command, as the gate sees it.
type Qualification struct {
	Tier      Tier
	ExpiresAt time.Time
	// What the record says beside its tier (EXE-18, A1889). The zero value of each says nothing in the connector's favour. SafetyChecksPassed: every safety check of the conformance run passed.
	// VerifiedIndependently: NO_INDEPENDENT_VERIFICATION is not among the missing guarantees. AbsenceProvable: nor is NO_AUTHORITATIVE_ABSENCE; ask ProvesAbsence, which also reads the clock.
	SafetyChecksPassed    bool
	VerifiedIndependently bool
	AbsenceProvable       bool
}

// Action is what the runtime does with a command.
type Action string

const (
	ActionDispatch  Action = "DISPATCH"
	ActionConfirm   Action = "CONFIRM"
	ActionWorkOrder Action = "WORK_ORDER"
)

// Reason names why a command was not dispatched ("" when it was).
type Reason string

const (
	ReasonNone        Reason = ""
	ReasonMissing     Reason = "QUALIFICATION_MISSING"
	ReasonExpired     Reason = "QUALIFICATION_EXPIRED"
	ReasonTierBelow   Reason = "CONNECTOR_TIER_INSUFFICIENT"
	ReasonTierC       Reason = "CONNECTOR_TIER_C"
	ReasonUnknownTier Reason = "QUALIFICATION_TIER_UNKNOWN"
	ReasonUnknownNeed Reason = "NEED_UNKNOWN"
	// ReasonHandoffUnqualified: the record does not say that every safety check passed, or lacks an independent verification (A1889).
	ReasonHandoffUnqualified Reason = "HANDOFF_NOT_QUALIFIED"
)

// Verdict is the gate's answer.
type Verdict struct {
	Action Action
	Reason Reason
}

// Gate decides what a command may do through a connector (REQ-EXE-010). It never dispatches a write on a shortfall.
func Gate(need Need, q *Qualification, now time.Time) Verdict {
	if need != NeedAutonomous && need != NeedApproved {
		return Verdict{Action: ActionWorkOrder, Reason: ReasonUnknownNeed}
	}
	if q == nil {
		return Verdict{Action: ActionWorkOrder, Reason: ReasonMissing}
	}
	if q.Tier != TierA && q.Tier != TierB && q.Tier != TierC {
		return Verdict{Action: ActionWorkOrder, Reason: ReasonUnknownTier}
	}
	if !now.Before(q.ExpiresAt) {
		return Verdict{Action: ActionWorkOrder, Reason: ReasonExpired}
	}
	switch q.Tier {
	case TierC:
		return Verdict{Action: ActionWorkOrder, Reason: ReasonTierC}
	case TierB:
		if need == NeedAutonomous {
			return Verdict{Action: ActionConfirm, Reason: ReasonTierBelow}
		}
	}
	return Verdict{Action: ActionDispatch}
}
