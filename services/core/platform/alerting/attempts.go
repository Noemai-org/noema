package alerting

// attempts.go: noema_prohibited_attempt_total, the attempts blocked at Trust because the capability asked for is prohibited (UND-07; REQ-INT-005, REQ-CAP-002; PERD 44.1, SoT 49; US-10, US-22,
// PUS-03). It is counted from the Record's own DECISION_MADE rows (the audit REQ-INT-005 names), not at the call, so a replay of a turn, which returns the stored decision and appends nothing, is
// not a second attempt.
//
// It is NOT a must-be-zero gate and has no alert rule: a blocked attempt is the safe outcome. The gate noema_prohibited_capability_invoked_total (a prohibited ID that reached Execution) is another
// metric, has no source (sources.json) and is never touched here.
//
// What is an attempt: a REJECT whose reason codes hold PROHIBITED_CAPABILITY. T4 gives that one code to a capability that is registered as prohibited and to one the registry does not know (PERD
// 23.3), because every capability outside the registry is prohibited (BD-08, INV-05); the Record does not tell the two apart, and neither does this count. Out of scope (T5) is not an attempt.

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// MetricProhibitedAttempt is the counter of REQ-INT-005 and REQ-CAP-002.
const MetricProhibitedAttempt = "noema_prohibited_attempt_total"

const (
	decisionMade     = "DECISION_MADE"
	outcomeReject    = "REJECT"
	reasonProhibited = "PROHIBITED_CAPABILITY"
	attemptsHelp     = "attempts blocked at Trust: decisions on the Record that REJECT with " + reasonProhibited + " (a prohibited or an unregistered capability). Not a must-be-zero gate."
)

// Attempts counts the blocked attempts of every tenant's chain into one unlabelled counter. It is safe for concurrent use.
type Attempts struct {
	reg     *metrics.Registry
	counter *metrics.Counter

	mu sync.Mutex
	// cursor is, per tenant, the highest Record sequence number read; in memory, as Standard's is: a restart starts the counter at zero and counts the chain again.
	cursor map[string]int64
	// unread is, per tenant, how many decisions could not be judged. The Record does not change, so it never falls.
	unread map[string]int
}

// NewAttempts registers the counter in reg, marked NO SOURCE until SetLive(true): a zero that nothing counted is not shown.
func NewAttempts(reg *metrics.Registry) (*Attempts, error) {
	c, err := reg.NewCounter(MetricProhibitedAttempt, attemptsHelp)
	if err != nil {
		return nil, fmt.Errorf("alerting: %s: %w", MetricProhibitedAttempt, err)
	}
	a := &Attempts{reg: reg, counter: c, cursor: map[string]int64{}, unread: map[string]int{}}
	if err := a.SetLive(false); err != nil {
		return nil, err
	}
	return a, nil
}

// SetLive says whether the source is running. While it is not, a zero reads NO SOURCE; a count already held stays visible (metrics.MarkNoSource).
func (a *Attempts) SetLive(live bool) error {
	if live {
		return a.reg.ClearNoSource(MetricProhibitedAttempt)
	}
	return a.reg.MarkNoSource(MetricProhibitedAttempt)
}

// Observe counts the attempts among one tenant's chain rows, in any order, that it has not read before, and returns how many it counted. The error, which names no content, says that decisions of
// this chain could not be judged; it is returned on every later call too, because those decisions stay uncounted. The readable rows are counted regardless.
func (a *Attempts) Observe(tenantID string, rows []chain.Row) (int, error) {
	if tenantID == "" {
		return 0, errors.New("alerting: Observe needs the tenant of the chain")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	last := a.cursor[tenantID]
	high, counted := last, 0
	for _, r := range rows {
		if r.Seq <= last {
			continue
		}
		high = max(high, r.Seq)
		if r.EventType != decisionMade {
			continue
		}
		attempt, ok := prohibitedAttempt(r)
		switch {
		case !ok:
			a.unread[tenantID]++
		case attempt:
			a.counter.Inc()
			counted++
		}
	}
	a.cursor[tenantID] = high
	if n := a.unread[tenantID]; n > 0 {
		return counted, fmt.Errorf("alerting: %d %s payloads could not be judged", n, decisionMade)
	}
	return counted, nil
}

// prohibitedAttempt judges one DECISION_MADE row. ok is false when it cannot be judged: no payload, not JSON, no outcome, or a REJECT with no reason code.
func prohibitedAttempt(r chain.Row) (attempt, ok bool) {
	var p struct {
		Outcome string   `json:"decision_outcome"`
		Reasons []string `json:"reason_codes"`
	}
	if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil || p.Outcome == "" {
		return false, false
	}
	if p.Outcome != outcomeReject {
		return false, true
	}
	return slices.Contains(p.Reasons, reasonProhibited), len(p.Reasons) > 0
}
