// Package derive works out what a person reads of an approval and of an action from the facts the database gave (UI-08 slice 4; REQ-UI-003, REQ-TRU-017; INV-04, INV-12, AGENT-13, AGENT-21;
// A1901 items 4 and 6, A1903). It is the one place where the state of an approval after its answer, the status of an action and its nine stages are decided, and each decision is a table in the test.
//
// The rule that runs through it: only a verified ACHIEVED verdict of the Record is a resolution. A step that was sent, a state of the workflow that says COMPLETED, an HTTP 200 or a verdict word
// nobody knows is never success; an action that ended with no verdict after something was sent is an unknown outcome, and an open action is never a failure. Every text here is plain words, holds no
// internal code and no run of five digits.
//
// May import: the standard library only.
//
// Must never: read a clock, the database or a request; return a code as a word; call anything a success that the Record did not verify.
package derive

import "time"

// ApprovalFacts are what the database says of one confirmation request (migration 0234). Times are the database's.
type ApprovalFacts struct {
	RequestID, CorrelationID, Capability string
	RequestedAt, ExpiresAt               time.Time
	PacketHash, PacketJSON               string // the stored text and its hash: the page's backend checks the one against the other before it shows anything of it
	BindingHash                          string // the request's own stored binding hash: told to the identity provider with a step-up, never shown (A2305)
	Response                             string // "", ACCEPT or DECLINE
	AnsweredAt                           *time.Time
	Expired                              bool // unanswered and past its expiry (the database's clock)
	InvestigationID, InvestigationState  string
	Verdict                              string // the Record's latest verdict of the action, "" when none
	Dispatched, SlotUnknown              bool
}

// ApprovalState is where an approval is. After an answer it is the real state of the action, never the answer alone.
type ApprovalState string

// The states of console-approvals-list.v1.
const (
	AwaitingDecision ApprovalState = "AWAITING_DECISION"
	Declined         ApprovalState = "DECLINED"
	ApprovalExpired  ApprovalState = "EXPIRED"
	CheckingAgain    ApprovalState = "APPROVED_CHECKING_AGAIN"
	Sent             ApprovalState = "APPROVED_SENT"
	Verified         ApprovalState = "APPROVED_VERIFIED"
	RefusedChanged   ApprovalState = "APPROVED_REFUSED_CHANGED"
	OutcomeUnknown   ApprovalState = "APPROVED_OUTCOME_UNKNOWN"
	NotAchieved      ApprovalState = "APPROVED_NOT_ACHIEVED"
)

var knownVerdicts = map[string]bool{"ACHIEVED": true, "NOT_ACHIEVED": true, "PARTIALLY_ACHIEVED": true, "PENDING_EXTERNAL": true, "UNKNOWN": true, "COMPENSATED": true}

func notAchieved(v string) bool {
	return v == "NOT_ACHIEVED" || v == "PARTIALLY_ACHIEVED" || v == "COMPENSATED"
}

// ApprovalOf is the state of an approval. A verdict outranks every state of the workflow; a verdict word that is not one of the six is an unknown outcome.
func ApprovalOf(f ApprovalFacts) ApprovalState {
	switch f.Response {
	case "DECLINE":
		return Declined
	case "ACCEPT":
		switch {
		case f.Verdict == "ACHIEVED":
			return Verified
		case f.Verdict == "UNKNOWN" || (f.Verdict != "" && !knownVerdicts[f.Verdict]) || f.SlotUnknown || f.InvestigationState == "BLOCKED_UNKNOWN":
			return OutcomeUnknown
		case notAchieved(f.Verdict):
			return NotAchieved
		case f.Verdict == "PENDING_EXTERNAL" || f.Dispatched:
			return Sent
		}
		switch f.InvestigationState {
		case "REJECTED", "REJECTED_AT_GATE", "ESCALATING", "ESCALATED", "EXPIRED", "DORMANT":
			return RefusedChanged
		}
		return CheckingAgain
	}
	if f.Expired {
		return ApprovalExpired
	}
	return AwaitingDecision
}

// ApprovalWords is what a person reads for a state. No word is a code.
func ApprovalWords(s ApprovalState) string {
	switch s {
	case AwaitingDecision:
		return "Waiting for your decision"
	case Declined:
		return "Declined"
	case ApprovalExpired:
		return "Expired before anyone answered"
	case CheckingAgain:
		return "Approved: Decurrent is checking again"
	case Sent:
		return "Approved: sent, waiting for the result check"
	case Verified:
		return "Approved: done and verified"
	case RefusedChanged:
		return "Approved, then refused: something changed"
	case OutcomeUnknown:
		return "Approved: the outcome is not known"
	case NotAchieved:
		return "Approved: sent, but the result was not achieved"
	}
	return "State not known"
}

// ActionFacts are what the database says of one investigation and the Record's events of its correlation (migration 0234): the first time of each event the timeline names, the latest decision,
// the latest verdict and the latest approval. Nothing here is a payload, a hash or a subject.
type ActionFacts struct {
	Ref, State                                                     string
	UpdatedAt                                                      time.Time
	StartedAt, UnderstoodAt, GateRefusedAt, EvidenceAt, DecisionAt *time.Time
	DecisionOutcome, DecisionMode, DecisionReason                  string
	ApprovalRequestedAt, ApprovalAnsweredAt                        *time.Time
	ApprovalResponse                                               string
	ApprovalExpired                                                bool
	GrantAt, GrantVoidAt, DispatchAt, SlotUnknownAt, VerdictAt     *time.Time
	Verdict, Capability, TargetMasked                              string
}

// ActionStatus is how far an action got, in the words of console-actions-list.v1.
type ActionStatus string

// The statuses of console-action-detail.v1.
const (
	StatusInProgress        ActionStatus = "IN_PROGRESS"
	StatusWaitingForAPerson ActionStatus = "WAITING_FOR_A_PERSON"
	StatusVerifiedResolved  ActionStatus = "VERIFIED_RESOLVED"
	StatusHandedOff         ActionStatus = "HANDED_OFF"
	StatusRefused           ActionStatus = "REFUSED"
	StatusNotAchieved       ActionStatus = "NOT_ACHIEVED"
	StatusOutcomeUnknown    ActionStatus = "OUTCOME_UNKNOWN"
	StatusExpired           ActionStatus = "EXPIRED"
	StatusAnsweredNoAction  ActionStatus = "ANSWERED_NO_ACTION"
)

// StatusOf is the status of an action. Order matters: a verdict first, then an unknown, then the state the workflow is in.
func StatusOf(f ActionFacts) ActionStatus {
	switch {
	case f.Verdict == "ACHIEVED" && f.State == "COMPLETED" && !handedOff(f):
		return StatusVerifiedResolved // a handed-off action is with a person: an earlier verified write never says it is resolved (SR2 on #1904; A2320; AGENT-21)
	case f.Verdict == "UNKNOWN" || (f.Verdict != "" && !knownVerdicts[f.Verdict]) || f.SlotUnknownAt != nil || f.State == "BLOCKED_UNKNOWN":
		return StatusOutcomeUnknown
	case notAchieved(f.Verdict):
		return StatusNotAchieved
	case f.Verdict == "PENDING_EXTERNAL":
		return StatusInProgress
	case f.DecisionMode == "SHADOW" && f.DecisionOutcome != "":
		return StatusAnsweredNoAction // SHADOW: nothing was sent; it is never counted with a real result
	case f.ApprovalResponse == "DECLINE" || f.GateRefusedAt != nil || f.DecisionOutcome == "REJECT" || f.State == "REJECTED" || f.State == "REJECTED_AT_GATE":
		return StatusRefused
	case f.State == "ESCALATING" || f.State == "ESCALATED" || f.DecisionOutcome == "ESCALATE":
		return StatusHandedOff
	case f.State == "EXPIRED" || f.State == "DORMANT" || (f.ApprovalExpired && f.ApprovalRequestedAt != nil):
		return StatusExpired
	case f.State == "AWAITING_CONFIRMATION" || f.State == "AWAITING_CLARIFICATION" || (f.ApprovalRequestedAt != nil && f.ApprovalResponse == "" && !f.ApprovalExpired):
		return StatusWaitingForAPerson
	case f.State == "COMPLETED" && f.DispatchAt != nil:
		return StatusOutcomeUnknown // something was sent and no verdict ever said it worked: never success
	case f.State == "COMPLETED":
		return StatusAnsweredNoAction
	}
	return StatusInProgress
}

// handedOff is whether the action is with a person: the workflow is escalating or escalated, or its decision was ESCALATE.
func handedOff(f ActionFacts) bool {
	return f.State == "ESCALATING" || f.State == "ESCALATED" || f.DecisionOutcome == "ESCALATE"
}

// StatusWords is what a person reads for a status.
func StatusWords(f ActionFacts) string {
	if f.DecisionMode == "SHADOW" && f.DecisionOutcome != "" && StatusOf(f) == StatusAnsweredNoAction {
		return "Practice run: nothing was sent"
	}
	switch StatusOf(f) {
	case StatusVerifiedResolved:
		return "Resolved and verified"
	case StatusWaitingForAPerson:
		return "Waiting for a person"
	case StatusHandedOff:
		return "Handed to a person"
	case StatusRefused:
		return "Refused"
	case StatusNotAchieved:
		return "Sent, but the result was not achieved"
	case StatusOutcomeUnknown:
		return "The outcome is not known"
	case StatusExpired:
		return "Expired"
	case StatusAnsweredNoAction:
		return "Answered, no action needed"
	}
	return "In progress"
}

// CheckAgainOffered is true for an unknown outcome and for nothing else (A1901 item 6).
func CheckAgainOffered(f ActionFacts) bool { return StatusOf(f) == StatusOutcomeUnknown }

// Stage is one of the nine stages of an action.
type Stage struct {
	Kind, State string
	At          *time.Time
	Text        string
}

const (
	done, notReached, notApplicable, unknown, failed = "DONE", "NOT_REACHED", "NOT_APPLICABLE", "UNKNOWN", "FAILED"
)

// StagesOf is the nine stages in their fixed order. A stage with no event is not reached; an approval nobody asked for is not applicable; an unknown outcome is never done.
func StagesOf(f ActionFacts) [9]Stage {
	var s [9]Stage
	set := func(i int, kind, state string, at *time.Time, text string) {
		s[i] = Stage{Kind: kind, State: state, At: at, Text: text}
	}
	if f.StartedAt != nil {
		set(0, "REQUEST", done, f.StartedAt, "Decurrent received the request.")
	} else {
		set(0, "REQUEST", notReached, nil, "No record of the request yet.")
	}
	switch {
	case f.GateRefusedAt != nil:
		set(1, "UNDERSTANDING", failed, f.GateRefusedAt, "Decurrent could not accept what was asked.")
	case f.UnderstoodAt != nil:
		set(1, "UNDERSTANDING", done, f.UnderstoodAt, "Decurrent understood the request and checked it.")
	default:
		set(1, "UNDERSTANDING", notReached, nil, "Decurrent has not understood the request yet.")
	}
	if f.EvidenceAt != nil {
		set(2, "EVIDENCE", done, f.EvidenceAt, "Decurrent read the evidence it needed.")
	} else {
		set(2, "EVIDENCE", notReached, nil, "No evidence has been read yet.")
	}
	if f.DecisionAt != nil {
		set(3, "DECISION", done, f.DecisionAt, decisionWords(f))
	} else {
		set(3, "DECISION", notReached, nil, "No decision has been made yet.")
	}
	switch {
	case f.ApprovalResponse == "ACCEPT":
		set(4, "APPROVAL", done, f.ApprovalAnsweredAt, "A person approved the action.")
	case f.ApprovalResponse == "DECLINE":
		set(4, "APPROVAL", failed, f.ApprovalAnsweredAt, "A person declined the action.")
	case f.ApprovalExpired && f.ApprovalRequestedAt != nil:
		set(4, "APPROVAL", failed, f.ApprovalRequestedAt, "Nobody answered before the approval expired.")
	case f.ApprovalRequestedAt != nil:
		set(4, "APPROVAL", notReached, f.ApprovalRequestedAt, "Waiting for a person to answer.")
	case f.DecisionAt != nil:
		set(4, "APPROVAL", notApplicable, nil, "No approval was needed.")
	default:
		set(4, "APPROVAL", notReached, nil, "Not reached yet.")
	}
	switch {
	case f.GrantVoidAt != nil:
		set(5, "GRANT", failed, f.GrantVoidAt, "The permission to act was withdrawn before it was used.")
	case f.GrantAt != nil:
		set(5, "GRANT", done, f.GrantAt, "Decurrent issued a single-use permission to act.")
	case f.DecisionAt != nil && (f.ApprovalResponse == "DECLINE" || f.DecisionOutcome == "REJECT" || f.DecisionOutcome == "ESCALATE"):
		set(5, "GRANT", notApplicable, nil, "No permission to act was issued.")
	default:
		set(5, "GRANT", notReached, nil, "Not reached yet.")
	}
	switch {
	case f.SlotUnknownAt != nil && f.DispatchAt != nil:
		set(6, "ACTION", unknown, f.DispatchAt, "The action was sent, and it is not known whether it took effect.")
	case f.DispatchAt != nil && f.DecisionMode == "SHADOW":
		set(6, "ACTION", notApplicable, nil, "Practice run: nothing was sent.")
	case f.DispatchAt != nil:
		set(6, "ACTION", done, f.DispatchAt, "The action was sent through the connector.")
	default:
		set(6, "ACTION", notReached, nil, "Nothing has been sent.")
	}
	switch {
	case f.Verdict == "ACHIEVED":
		set(7, "OUTCOME", done, f.VerdictAt, "The result was checked and it was achieved.")
	case f.Verdict == "UNKNOWN" || (f.Verdict != "" && !knownVerdicts[f.Verdict]) || f.SlotUnknownAt != nil || f.State == "BLOCKED_UNKNOWN":
		set(7, "OUTCOME", unknown, f.VerdictAt, "The result could not be confirmed. It is not counted as done.")
	case notAchieved(f.Verdict):
		set(7, "OUTCOME", failed, f.VerdictAt, "The result was checked and it was not achieved.")
	case f.Verdict == "PENDING_EXTERNAL":
		set(7, "OUTCOME", notReached, f.VerdictAt, "Waiting for the other system to finish.")
	default:
		set(7, "OUTCOME", notReached, nil, "No result has been checked yet.")
	}
	switch {
	case f.Verdict == "ACHIEVED" && f.VerdictAt != nil:
		set(8, "PROOF", done, f.VerdictAt, "The record of what happened is sealed and can be checked.")
	case f.DispatchAt != nil || f.VerdictAt != nil:
		set(8, "PROOF", unknown, nil, "The proof is not complete.")
	default:
		set(8, "PROOF", notReached, nil, "Nothing to prove yet.")
	}
	return s
}

func decisionWords(f ActionFacts) string {
	switch f.DecisionOutcome {
	case "ALLOW":
		return "Decurrent decided the action was safe to take."
	case "CONFIRM":
		return "Decurrent decided a person must approve first."
	case "ESCALATE":
		return "Decurrent decided to hand this to a person."
	case "REJECT":
		return "Decurrent decided not to act."
	case "CLARIFY":
		return "Decurrent decided to ask a question first."
	case "WAIT":
		return "Decurrent decided to wait for more information."
	}
	return "Decurrent made a decision."
}
