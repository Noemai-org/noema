package metrics

import (
	"github.com/Noemai-org/noema/services/core/console/read"
)

// the words of how an action ended or stands (console-analytics volume.how_ended). An action that has not ended is open and is never a failure (A1903); an unknown outcome is never a success (AGENT-21).
const (
	wVerified     = "Verified resolution"
	wHandedOff    = "Handed off"
	wRefused      = "Refused"
	wExpired      = "Expired"
	wNoAction     = "Answered without an action"
	wCompleted    = "Completed"
	wOpenApproval = "Open: waiting for an approval"
	wOpenUnknown  = "Open: outcome unknown"
	wOpen         = "Open"
)

// ended is the four states an action does not leave (orchestrator/collapse_test.go); every other is open.
func ended(state string) bool {
	switch state {
	case "COMPLETED", "REJECTED", "ESCALATED", "EXPIRED":
		return true
	}
	return false
}

func isTrue(b *bool) bool { return b != nil && *b }

// verified is an action that ended COMPLETED with at least one receipt and every receipt's latest verdict ACHIEVED. A sent action or a 200 is never enough (AGENT-21).
func verified(c read.ActionFact) bool {
	return c.State == "COMPLETED" && c.Receipts > 0 && isTrue(c.AllAchieved)
}

// answeredWithoutAction is an action that ended COMPLETED with no grant and no receipt.
func answeredWithoutAction(c read.ActionFact) bool {
	return c.State == "COMPLETED" && !c.HasGrant && c.Receipts == 0
}

// outcome is how an action ended or stands, in words.
func outcome(c read.ActionFact) string {
	switch c.State {
	case "COMPLETED":
		switch {
		case verified(c):
			return wVerified
		case answeredWithoutAction(c):
			return wNoAction
		}
		return wCompleted
	case "REJECTED":
		return wRefused
	case "ESCALATED":
		return wHandedOff
	case "EXPIRED":
		return wExpired
	}
	switch {
	case isTrue(c.LatestUnknown):
		return wOpenUnknown
	case c.Approval == "WAITING":
		return wOpenApproval
	}
	return wOpen
}

// withoutPerson is an action that ended verified in GOVERNED with no approval request at all.
func withoutPerson(c read.ActionFact) bool {
	return verified(c) && c.Mode != nil && *c.Mode == "GOVERNED" && c.Approval == "NONE"
}

// withApproval is an action that ended verified with an approval that was accepted.
func withApproval(c read.ActionFact) bool { return verified(c) && c.Approval == "ACCEPT" }

// achieved is a verified action whose verdicts agree on which is the latest: one whose newest verdict by stamp and newest by id differ is never counted as achieved, whichever way they differ, so a verifier's
// clock cannot make an action a success (migration 0242, AGENT-21). A missing verdict is already not verified.
func achieved(c read.ActionFact) bool { return verified(c) && !c.VerdictsDiffer }

// recordedGoverned is an action whose decision was made in GOVERNED, as the decision recorded it (migration 0242). A mode that is not recorded is not GOVERNED: the grant's mode alone does not make it so.
func recordedGoverned(c read.ActionFact) bool {
	return c.RecordedMode != nil && *c.RecordedMode == "GOVERNED"
}
