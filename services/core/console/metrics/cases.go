package metrics

import (
	"github.com/Noemai-org/noema/services/core/console/read"
)

// the words of how a case ended or stands (console-analytics volume.how_ended). A case that has not ended is open and is never a failure (A1903); an unknown outcome is never a success (AGENT-21).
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

// ended is the four states a case does not leave (orchestrator/collapse_test.go); every other is open.
func ended(state string) bool {
	switch state {
	case "COMPLETED", "REJECTED", "ESCALATED", "EXPIRED":
		return true
	}
	return false
}

func isTrue(b *bool) bool { return b != nil && *b }

// verified is a case that ended COMPLETED with at least one receipt and every receipt's latest verdict ACHIEVED. A sent action or a 200 is never enough (AGENT-21).
func verified(c read.CaseFact) bool {
	return c.State == "COMPLETED" && c.Receipts > 0 && isTrue(c.AllAchieved)
}

// answeredWithoutAction is a case that ended COMPLETED with no grant and no receipt.
func answeredWithoutAction(c read.CaseFact) bool {
	return c.State == "COMPLETED" && !c.HasGrant && c.Receipts == 0
}

// outcome is how a case ended or stands, in words.
func outcome(c read.CaseFact) string {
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

// withoutPerson is a case that ended verified in GOVERNED with no approval request at all.
func withoutPerson(c read.CaseFact) bool {
	return verified(c) && c.Mode != nil && *c.Mode == "GOVERNED" && c.Approval == "NONE"
}

// withApproval is a case that ended verified with an approval that was accepted.
func withApproval(c read.CaseFact) bool { return verified(c) && c.Approval == "ACCEPT" }
