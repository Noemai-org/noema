package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
	"github.com/Noemai-org/noema/services/core/record/chain"
)

// wait_failed.go hands off an action whose evaluation failed as often as the pack allows (A2315, OD-P-326; REQ-TRU-010, REQ-RCV-001; INV-01, INV-03, INV-07, INV-12, INV-30; EC-E16). Trust decides it, the move to
// ESCALATING follows, and then the handoff of that decision starts as any other. A process can stop between any two of the three: each is asked for again from what the Record says, and is made once. ESCALATED is
// claimed by none of them: it needs a delivery that Outcome verified (A1850).

// handoffStarter is the write runner's StartHandoff.
type handoffStarter interface {
	StartHandoff(ctx context.Context, s orchestrator.Session, inv orchestrator.Investigation, d orchestrator.Decision, grantID string) error
}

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

// escalatingNow is the investigation after the move that gave up.
func escalatingNow(inv orchestrator.Investigation) orchestrator.Investigation {
	inv.State, inv.Version = "ESCALATING", inv.Version+1
	return inv
}

// failedDecision is the recorded decision of a failed evaluation, by its id.
func failedDecision(id, intentRef string) orchestrator.Decision {
	return orchestrator.Decision{ID: id, Outcome: contracts.EnumsV1DecisionOutcomeESCALATE, IntentRef: intentRef}
}

// failedSinceRepeat is the decision of a failed evaluation that the Record holds after the last repeat of the investigation, or none.
func failedSinceRepeat(rows []chain.Row, investigationID, correlationID string) (string, error) {
	from := 0
	for i, r := range rows {
		if r.EventType == "INVESTIGATION_RESUMED" && r.ObjectRef == investigationID {
			from = i + 1
		}
	}
	id, _, _, err := unstartedHandoff(rows[from:], correlationID)
	return id, err
}

// startOwed starts, once the Record has been still for a run's time, the handoffs that a stopped process or a fault left unstarted. The start is asked for again and not the evaluation: no target is written to by it, and
// the workflow is one for each decision. Each has a time of its own, so one that hangs does not hold the others.
func (c *waitContinuation) startOwed(ctx context.Context, tenantID string) {
	waiting, err := c.list(ctx, tenantID, (*investigations.Store).Escalating)
	if err != nil || len(waiting) == 0 {
		if err != nil {
			c.failed("", err)
		}
		return
	}
	rows, err := c.chainOf(ctx, tenantID)
	if err != nil {
		c.failed("", err)
		return
	}
	for _, a := range waiting {
		_, _, owed, err := unstartedHandoff(rows, a.CorrelationID)
		if err == nil && owed {
			err = c.startAgain(ctx, tenantID, a)
		}
		if err != nil {
			c.failed(a.Investigation.ID, err)
		}
	}
}

func (c *waitContinuation) chainOf(ctx context.Context, tenantID string) ([]chain.Row, error) {
	ctx, cancel := context.WithTimeout(ctx, c.run)
	defer cancel()
	return c.rows.Chain(ctx, tenantID)
}

// startAgain reads the Record once more, because the starts before this one took time.
func (c *waitContinuation) startAgain(ctx context.Context, tenantID string, a investigations.About) error {
	ctx, cancel := context.WithTimeout(ctx, c.run)
	defer cancel()
	rows, err := c.rows.Chain(ctx, tenantID)
	if err != nil {
		return err
	}
	decisionID, grantID, owed, err := unstartedHandoff(rows, a.CorrelationID)
	if err != nil || !owed {
		return err
	}
	switch err := stoppedIn(rows, c.clock.Now(), c.run, a.CorrelationID); {
	case errors.Is(err, errAnswerInFlight), errors.Is(err, slotanswer.ErrSuperseded): // it may be starting now, or it started: its first write spent a grant
		return nil
	case err != nil:
		return err
	}
	s, err := c.sessionOf(ctx, tenantID, a.CorrelationID)
	if err != nil {
		return err
	}
	return c.handoffs.StartHandoff(telemetry.WithCorrelation(ctx, a.CorrelationID), s, a.Investigation, failedDecision(decisionID, a.IntentRef), grantID)
}

// unstartedHandoff reads from the Record the decision of a failed evaluation whose handoff may not have started. It is owed while Trust has not answered for its first write, and when Trust allowed it: then the grant that
// was issued is the one to start with. When Trust refused, the refusal stands, as it does for any handoff. A later handoff of the same conversation takes its place.
func unstartedHandoff(rows []chain.Row, correlationID string) (decisionID, grantID string, owed bool, err error) {
	var allowed string
	for _, r := range rows {
		if r.CorrelationID != correlationID || (r.EventType != "DECISION_MADE" && r.EventType != "GRANT_ISSUED") {
			continue
		}
		var p struct {
			DecisionID  string   `json:"decision_id"`
			Outcome     string   `json:"decision_outcome"`
			Reasons     []string `json:"reason_codes"`
			Disposition string   `json:"disposition_decision_id"`
			GrantID     string   `json:"grant_id"`
		}
		if r.Payload == nil || json.Unmarshal([]byte(*r.Payload), &p) != nil {
			return "", "", false, errAnswerContext
		}
		switch {
		case r.EventType == "GRANT_ISSUED":
			if allowed != "" && p.DecisionID == allowed {
				grantID, owed = p.GrantID, true
			}
		case p.Outcome == "ESCALATE" && p.Disposition == "":
			decisionID, grantID, allowed, owed = "", "", "", false
			if slices.Contains(p.Reasons, "EVALUATION_FAILED") {
				decisionID, owed = p.DecisionID, true
			}
		case decisionID != "":
			grantID, allowed, owed = "", "", false
			if p.Outcome == "ALLOW" && p.Disposition == decisionID {
				allowed = p.DecisionID
			}
		}
	}
	return decisionID, grantID, owed, nil
}
