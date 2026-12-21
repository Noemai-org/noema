package proposalgateway

// BEN-39 P7: the agent-edge limits (A1490 §1.3 "No probing": per-agent rate limits and per-target repeated-denial throttling; A1490 D9 and the sixth amendment; the
// A1512 threat table, "Threshold probing and structuring" and "Flooding"; cases 32 and 33). They sit at the edge, beside T11's per-principal rate (REQ-TRU-012),
// which Trust applies to every write whatever its mode.
//
// Every value is the Founders' (A1490 D16) and comes from the deployment's configuration. None is stated here, none has a default, and none has a ceiling of its own
// (AGENT-16). A missing or non-positive value is not a setting: Valid refuses it, and the journal then refuses every receipt (fail closed). The counts are read
// from the Record, the only store (INV-30); there is no counter table and no in-process count.

import (
	"errors"
	"time"
)

// Limits are the agent-edge limits of one deployment.
type Limits struct {
	// AgentRequests is how many proposals one agent may send in AgentWindow (case 33, flooding). Repeats count: each is appended. At the count, the next is refused,
	// retryable (REQUEST_RATE_LIMITED), and nothing is appended.
	AgentRequests int
	AgentWindow   time.Duration
	// TargetDenials is how many proposals of one principal for one target may be refused in DenialWindow (case 32, threshold probing). At the count, the principal's
	// next new proposal for that target, from any of its agents, is refused (RATE_LIMITED) before it is evaluated, and nothing is appended. A refusal is a
	// DECISION_MADE with the outcome REJECT or an INTENT_REJECTED_AT_GATE on the proposal's correlation; a received proposal with neither a decision nor a gate
	// refusal yet counts as one, so the limit is hard (A1675).
	TargetDenials int
	DenialWindow  time.Duration
	// SecurityEvents is how many SECURITY_EVENTs the edge appends for one agent's refused proposals in SecurityWindow (BEN-39 P7b; A1510 item 2: written after a
	// valid agent session, rate limited per agent). At the count, the agent's next refusal is answered exactly as before and no SECURITY_EVENT is appended.
	SecurityEvents int
	SecurityWindow time.Duration
}

// The journal's limit refusals and its configuration fault.
var (
	ErrRateLimited   = errors.New("proposalgateway: the agent sent more proposals than its configured rate")            // REQUEST_RATE_LIMITED, retryable
	ErrThrottled     = errors.New("proposalgateway: the principal's proposals for this target were refused too often")  // RATE_LIMITED
	ErrLimitsNotSet  = errors.New("proposalgateway: the agent-edge limits are not configured (no default, AGENT-16)")   // nothing is received
	errNoReceiptTime = errors.New("proposalgateway: a receipt needs the gateway's time to count the windows back from") // nothing is received
)

// Valid is nil only when every limit is set and positive.
func (l Limits) Valid() error {
	if l.AgentRequests <= 0 || l.AgentWindow <= 0 || l.TargetDenials <= 0 || l.DenialWindow <= 0 || l.SecurityEvents <= 0 || l.SecurityWindow <= 0 {
		return ErrLimitsNotSet
	}
	return nil
}

// agentOver is true when the agent's recorded proposals in the window have reached its rate.
func (l Limits) agentOver(n int) bool { return n >= l.AgentRequests }

// securityOver is true when the agent's SECURITY_EVENTs of one class in the window have reached the limit.
func (l Limits) securityOver(n int) bool { return n >= l.SecurityEvents }

// targetOver is true when the principal's refused and undecided proposals for the target in the window have reached the limit.
func (l Limits) targetOver(n int) bool { return n >= l.TargetDenials }

// agentSince and denialSince are the starts of the two windows, counted back from the receipt's time (the gateway's clock, INV-21). An event recorded at or before
// the start is outside the window.
func (l Limits) agentSince(at time.Time) time.Time  { return at.Add(-l.AgentWindow) }
func (l Limits) denialSince(at time.Time) time.Time { return at.Add(-l.DenialWindow) }

// securitySince is the start of the SECURITY_EVENT window, counted back from the refusal's time in the same way.
func (l Limits) securitySince(at time.Time) time.Time { return at.Add(-l.SecurityWindow) }
