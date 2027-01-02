package main

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// wait_failed.go hands off an action whose evaluation failed as often as the pack allows (A2315, OD-P-326; REQ-TRU-010, REQ-RCV-001; INV-01, INV-03, INV-07, INV-12, INV-30; EC-E16). Trust decides it, the move to
// ESCALATING follows, and then the handoff of that decision starts as any other. A process can stop between any two of the three: each is asked for again from what the Record says, and is made once. ESCALATED is
// claimed by none of them: it needs a delivery that Outcome verified (A1850).

// decideFailed has Trust record its decision. It is called while the row is locked, so nothing else moves the action meanwhile, and before the move: when it cannot be recorded nothing moves. The key is made of the
// evaluation, so a process that stopped after it, or whose move was not kept, finds the same decision.
func (c *waitContinuation) decideFailed(ctx context.Context, s orchestrator.Session, a investigations.About) (orchestrator.Decision, error) {
	ctx = telemetry.WithCorrelation(ctx, a.CorrelationID)
	return c.decider.DecideFailed(orchestrator.WithTurnID(ctx, keyOf("evaluation-failed", s.TenantID, a.Investigation)), s, a.IntentRef)
}

func (c *waitContinuation) sessionOf(ctx context.Context, tenantID, correlationID string) (orchestrator.Session, error) {
	w, err := tenantWaiting{rec: c.stores}.WaitingOf(ctx, tenantID, correlationID)
	if err != nil {
		return orchestrator.Session{}, err
	}
	return recordedSession(tenantID, w)
}

// failedSinceRepeat is the decision of a failed evaluation that the Record holds after the last repeat of the investigation, or none.
func failedSinceRepeat(rows []chain.Row, investigationID, correlationID string) (string, error) {
	from := 0
	for i, r := range rows {
		if r.EventType == "INVESTIGATION_RESUMED" && r.ObjectRef == investigationID {
			from = i + 1
		}
	}
	return heldFailure(rows[from:], correlationID)
}

// heldFailure reads from the Record the decision of a failed evaluation of this conversation, if the Record holds one that no later decision replaced. The handoff is that decision (A1906: there is no second record,
// and Trust writes it with the decision), so nothing else is started and nothing else is owed. A later decision of the same conversation takes its place.
func heldFailure(rows []chain.Row, correlationID string) (decisionID string, err error) {
	for _, r := range rows {
		if r.CorrelationID != correlationID || r.EventType != "DECISION_MADE" {
			continue
		}
		var p struct {
			DecisionID  string   `json:"decision_id"`
			Outcome     string   `json:"decision_outcome"`
			Reasons     []string `json:"reason_codes"`
			Disposition string   `json:"disposition_decision_id"`
		}
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
			return "", errAnswerContext
		}
		switch {
		case p.Outcome == "ESCALATE" && p.Disposition == "":
			decisionID = ""
			if slices.Contains(p.Reasons, "EVALUATION_FAILED") {
				decisionID = p.DecisionID
			}
		}
	}
	return decisionID, nil
}
