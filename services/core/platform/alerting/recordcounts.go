package alerting

// recordcounts.go: the slice-1 metrics of OBS-01 that are derived from facts the Record already holds (REQ-OBS-001; PERD 44.1, SoT 49; INV-21, AGENT-13, AGENT-16, AGENT-21). Like Attempts
// (attempts.go), each is counted from the Record's own rows, once, never at a call site, so a replay that appends nothing counts nothing. None is a must-be-zero gate and none has an alert rule or
// a threshold. Every label is a closed enum: a value outside it is not counted under a new series and not passed through; the row is reported as not judged. No label is a tenant, a reference or
// text (A2154).
//
// Source of each metric (the Record event, and the field read):
//
//	noema_trust_outcome_total{outcome}    DECISION_MADE, payload decision_outcome (the seven outcomes of REQ-TRU-001)
//	noema_escalation_total                DECISION_MADE whose decision_outcome is ESCALATE
//	noema_grant_voided_total{reason}      GRANT_VOIDED, body reason (chain.GrantVoidReasonsV4)
//	noema_clarification_total             CLARIFICATION_REQUESTED
//	noema_unknown_state_total             VERDICT whose verdict is UNKNOWN
//	noema_postcondition_unverified_total  VERDICT whose reason is POSTCONDITION_UNVERIFIED
//	noema_contradiction_freeze_total      CONTRADICTION_FREEZE_SET
//	noema_injection_detected_total        SECURITY_EVENT whose body kind is INJECTION_DETECTED
//	noema_case_deduplicated_total         INPUT_DEDUPLICATED (the name is SoT 49's)
//	noema_callback_delivery_failures_total CALLBACK_FAILED

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/Noemai-org/noema/services/core/platform/metrics"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// The slice-1 metric names (SoT 49).
const (
	MetricTrustOutcome            = "noema_trust_outcome_total"
	MetricGrantVoided             = "noema_grant_voided_total"
	MetricHandedToPerson          = "noema_escalation_total"
	MetricClarification           = "noema_clarification_total"
	MetricUnknownState            = "noema_unknown_state_total"
	MetricPostconditionUnverified = "noema_postcondition_unverified_total"
	MetricContradictionFreeze     = "noema_contradiction_freeze_total"
	MetricInjectionDetected       = "noema_injection_detected_total"
	MetricInputDeduplicated       = "noema_case_deduplicated_total"
	MetricCallbackFailures        = "noema_callback_delivery_failures_total"
)

const (
	eventDecision      = "DECISION_MADE"
	eventGrantVoided   = "GRANT_VOIDED"
	eventClarification = "CLARIFICATION_REQUESTED"
	eventVerdict       = "VERDICT"
	eventFreezeSet     = "CONTRADICTION_FREEZE_SET"
	eventDeduplicated  = "INPUT_DEDUPLICATED"
	eventCallbackFail  = "CALLBACK_FAILED"
	kindInjection      = "INJECTION_DETECTED"
	outcomeHandOff     = "ESCALATE"
	verdictUnknown     = "UNKNOWN"
	reasonUnverified   = "POSTCONDITION_UNVERIFIED"
)

// decisionOutcomes are the seven outcomes of REQ-TRU-001 (the set record/completeness reads).
var decisionOutcomes = []string{"ALLOW", "CLARIFY", "CONFIRM", "WAIT", "REJECT", "ESCALATE", "UNKNOWN"}

// RecordCounts counts the slice-1 metrics from the chain rows it is given. It is safe for concurrent use.
type RecordCounts struct {
	reg        *metrics.Registry
	outcome    *metrics.CounterVec
	voided     *metrics.CounterVec
	simple     map[string]*metrics.Counter // the unlabelled counters, by name
	unlabelled []string                    // their names, in registration order (the NO SOURCE mark covers each)

	mu sync.Mutex
	// cursor is, per tenant, the highest Record sequence number read; in memory, as Attempts' is.
	cursor map[string]int64
	// unread is, per tenant, how many rows could not be judged. The Record does not change, so it never falls.
	unread map[string]int
}

var simpleHelp = map[string]string{
	MetricHandedToPerson:          "decisions on the Record whose outcome is ESCALATE. Diagnostic, never proof of an outcome.",
	MetricClarification:           "CLARIFICATION_REQUESTED events on the Record. Diagnostic.",
	MetricUnknownState:            "VERDICT events on the Record whose verdict is UNKNOWN. Diagnostic.",
	MetricPostconditionUnverified: "VERDICT events on the Record whose reason is POSTCONDITION_UNVERIFIED. Diagnostic.",
	MetricContradictionFreeze:     "CONTRADICTION_FREEZE_SET events on the Record. Diagnostic.",
	MetricInjectionDetected:       "SECURITY_EVENT INJECTION_DETECTED events on the Record. Diagnostic.",
	MetricInputDeduplicated:       "INPUT_DEDUPLICATED events on the Record. Diagnostic.",
	MetricCallbackFailures:        "CALLBACK_FAILED events on the Record. Diagnostic.",
}

// NewRecordCounts registers the slice-1 metrics in reg, each marked NO SOURCE until SetLive(true): a zero that nothing counted is not shown.
func NewRecordCounts(reg *metrics.Registry) (*RecordCounts, error) {
	rc := &RecordCounts{reg: reg, simple: map[string]*metrics.Counter{}, cursor: map[string]int64{}, unread: map[string]int{}}
	var err error
	if rc.outcome, err = reg.NewCounterVec(MetricTrustOutcome, "decisions on the Record by outcome. Diagnostic, never proof of an outcome.", metrics.Label{Name: "outcome", Values: decisionOutcomes}); err != nil {
		return nil, fmt.Errorf("alerting: %s: %w", MetricTrustOutcome, err)
	}
	if rc.voided, err = reg.NewCounterVec(MetricGrantVoided, "GRANT_VOIDED events on the Record by reason. Diagnostic.", metrics.Label{Name: "reason", Values: chain.GrantVoidReasonsV4()}); err != nil {
		return nil, fmt.Errorf("alerting: %s: %w", MetricGrantVoided, err)
	}
	for _, name := range []string{MetricHandedToPerson, MetricClarification, MetricUnknownState, MetricPostconditionUnverified, MetricContradictionFreeze, MetricInjectionDetected, MetricInputDeduplicated, MetricCallbackFailures} {
		c, err := reg.NewCounter(name, simpleHelp[name])
		if err != nil {
			return nil, fmt.Errorf("alerting: %s: %w", name, err)
		}
		rc.simple[name] = c
		rc.unlabelled = append(rc.unlabelled, name)
	}
	if err := rc.SetLive(false); err != nil {
		return nil, err
	}
	return rc, nil
}

func (rc *RecordCounts) names() []string {
	return append([]string{MetricTrustOutcome, MetricGrantVoided}, rc.unlabelled...)
}

// SetLive says whether the source is running. While it is not, a zero reads NO SOURCE; a count already held stays visible (metrics.MarkNoSource).
func (rc *RecordCounts) SetLive(live bool) error {
	for _, n := range rc.names() {
		var err error
		if live {
			err = rc.reg.ClearNoSource(n)
		} else {
			err = rc.reg.MarkNoSource(n)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Observe counts the rows of one tenant's chain, in any order, that it has not read before, and returns how many counts it made. The error, which names no content, says that rows of this chain
// could not be judged (an unreadable body or payload, or a value outside an enum); it is returned on every later call too, because those rows stay uncounted. The readable rows are counted regardless.
func (rc *RecordCounts) Observe(tenantID string, rows []chain.Row) (int, error) {
	if tenantID == "" {
		return 0, errors.New("alerting: Observe needs the tenant of the chain")
	}
	rc.mu.Lock()
	defer rc.mu.Unlock()
	last := rc.cursor[tenantID]
	high, counted := last, 0
	seen := map[int64]bool{} // a sequence number given twice in one call is one row
	for _, r := range rows {
		if r.Seq <= last || seen[r.Seq] {
			continue
		}
		seen[r.Seq] = true
		high = max(high, r.Seq)
		n, ok := rc.count(r)
		counted += n
		if !ok {
			rc.unread[tenantID]++
		}
	}
	rc.cursor[tenantID] = high
	if n := rc.unread[tenantID]; n > 0 {
		return counted, fmt.Errorf("alerting: %d Record rows could not be judged for the slice-1 metrics", n)
	}
	return counted, nil
}

// count judges one row. ok is false when the row is of a watched type and cannot be judged.
func (rc *RecordCounts) count(r chain.Row) (counted int, ok bool) {
	switch r.EventType {
	case eventDecision:
		var p struct {
			Outcome string `json:"decision_outcome"`
		}
		if !payloadOf(r, &p) {
			return 0, false
		}
		c, err := rc.outcome.With(p.Outcome)
		if err != nil {
			return 0, false
		}
		c.Inc()
		counted = 1
		if p.Outcome == outcomeHandOff {
			rc.simple[MetricHandedToPerson].Inc()
			counted++
		}
		return counted, true
	case eventGrantVoided:
		var b struct {
			Reason string `json:"reason"`
		}
		if json.Unmarshal([]byte(r.Body), &b) != nil {
			return 0, false
		}
		c, err := rc.voided.With(b.Reason)
		if err != nil {
			return 0, false
		}
		c.Inc()
		return 1, true
	case eventVerdict:
		var p struct {
			Reason  string `json:"reason"`
			Verdict struct {
				Verdict string `json:"verdict"`
			} `json:"verdict"`
		}
		if !payloadOf(r, &p) {
			return 0, false
		}
		if p.Verdict.Verdict == verdictUnknown {
			rc.simple[MetricUnknownState].Inc()
			counted++
		}
		if p.Reason == reasonUnverified {
			rc.simple[MetricPostconditionUnverified].Inc()
			counted++
		}
		return counted, true
	case "SECURITY_EVENT":
		var b struct {
			Kind string `json:"kind"`
		}
		if json.Unmarshal([]byte(r.Body), &b) != nil {
			return 0, false
		}
		if b.Kind == kindInjection {
			rc.simple[MetricInjectionDetected].Inc()
			return 1, true
		}
		return 0, true
	case eventClarification:
		return rc.bump(MetricClarification)
	case eventFreezeSet:
		return rc.bump(MetricContradictionFreeze)
	case eventDeduplicated:
		return rc.bump(MetricInputDeduplicated)
	case eventCallbackFail:
		return rc.bump(MetricCallbackFailures)
	}
	return 0, true
}

func (rc *RecordCounts) bump(name string) (int, bool) {
	rc.simple[name].Inc()
	return 1, true
}

// payloadOf reads a row's payload into v; false when there is none or it is not JSON of that shape.
func payloadOf(r chain.Row, v any) bool {
	return r.Payload != nil && json.Unmarshal([]byte(*r.Payload), v) == nil
}
