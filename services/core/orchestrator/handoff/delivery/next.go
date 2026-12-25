// Package delivery takes a handoff to the connector of its own setting, once, and says on the Record when that ended without proof (EXE-18; REQ-TRU-010, REQ-EXE-006, REQ-AUD-001; INV-03, INV-04,
// INV-07, INV-30; A1852, A1855, A1869, A1881). It asks Trust for one grant, has Execution spend it, and has Outcome verify the write. It never sends, never decides, and never moves an investigation.
//
// Nothing here is a timer or a retry of a send. A round looks at what the Record says of a handoff and does the one thing that is due. A grant is stored before it is executed and is the only one that may
// ever be, so a retry, a crash or a second worker finds the same grant, which is spent once.
package delivery

import "time"

// Status is how a delivery ended without proof of arrival (the values of handoff-alert-payload.v1).
type Status string

// The four ends. Each is final for the machine: a held or failed send needs a fresh decision that a person starts.
const (
	Failed        Status = "FAILED"               // the handoff was not sent, or it is proven that it did not arrive
	Unknown       Status = "UNKNOWN"              // it may have been sent and nothing proves that it arrived: never sent again (A1881)
	Held          Status = "HELD_SENDING_STOPPED" // the kill switch stopped it: clearing the switch sends nothing by itself
	NotConfigured Status = "NOT_CONFIGURED"       // no channel holds for it
)

// Progress is what the Record says of one handoff and its one grant.
type Progress struct {
	Mode        string // the mode its decision was made in; empty when the decision was about no capability
	Destination string // of the setting version it is bound to; empty when none
	GrantID     string // empty until a grant is chosen
	ExpiresAt   time.Time
	VoidReason  string
	Spent       bool
	ReceiptID   string
	Verdict     string
}

// Step is the one thing that is due.
type Step int

// The steps.
const (
	Wait    Step = iota // nothing is due now
	Ask                 // ask Trust for the grant
	Execute             // have Execution spend the grant
	Recover             // the grant was spent, no answer was ever stored, and it can no longer be in flight: store that nothing is known
	Verify              // have Outcome verify the write
	Alert               // the delivery ended: say so
)

const (
	toConnector    = "CONNECTOR"
	writesDisabled = "WRITES_DISABLED"
	achieved       = "ACHIEVED"
	notAchieved    = "NOT_ACHIEVED"
)

// sends holds for the modes in which a handoff may leave Noema. A decision that names no mode was about no capability; the mode of the delivery itself then decides, at the grant and again at the send.
func sends(mode string) bool { return mode == "" || mode == "ASSISTED" || mode == "GOVERNED" }

// Next says what is due. The order of the questions is the order of a write, read backwards: what is known last counts first.
func Next(p Progress, now time.Time) (Step, Status) {
	switch {
	case p.Verdict == achieved:
		return Wait, "" // Outcome's sweep records the arrival
	case p.Verdict == notAchieved:
		return Alert, Failed
	case p.Verdict != "":
		return Alert, Unknown
	case p.VoidReason == writesDisabled:
		return Alert, Held
	case p.VoidReason != "":
		return Alert, Failed
	case p.ReceiptID != "":
		return Verify, ""
	case p.Spent && now.Before(p.ExpiresAt):
		return Wait, "" // another worker may be sending it now
	case p.Spent:
		return Recover, ""
	case p.GrantID != "":
		return Execute, "" // an expired grant is voided by Execution, which says so on the Record
	case p.Destination != toConnector || !sends(p.Mode):
		return Alert, NotConfigured
	}
	return Ask, ""
}
