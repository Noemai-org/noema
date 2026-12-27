package main

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/slotanswer"
	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/platform/telemetry"
)

// wait_repeats.go says how often a failed evaluation of an ended wait is run again (A2160, OD-P-315; REQ-RES-005, REQ-STM-001; INV-07, INV-30, AGENT-16): as often as the pack states, and then the
// investigation goes to ESCALATING on Trust's own decision (wait_failed.go), with an operator alert. A pack that states no number has one repeat: the first that fails is the last. The count is the Record's (investigations.RepeatsOf) and no
// workflow or process holds one.

// claimKind says what is known of the evaluation that failed.
type claimKind int

const (
	claimOwed  claimKind = iota // a start of the process: the one that ran it is taken to have stopped
	claimStill                  // a round: nothing is done unless the Record has been still for a run's time
	claimEnded                  // this process's own run of it has just failed: only the escalation can follow at once
)

// claim records the next repeat, and is true when the caller is to run it; or records, once, that the last repeat failed. When neither is due, or another worker or a person was first, it is false with no
// error. What could not be recorded was not done: the next round asks again.
func (c *waitContinuation) claim(ctx context.Context, tenantID string, a investigations.About, kind claimKind) (bool, error) {
	store, err := c.stores.For(tenantID)
	if err != nil {
		return false, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.run)
	defer cancel()
	who, unknown := c.sessionOf(ctx, tenantID, a.CorrelationID) // read before the row is locked, so that one claim never waits for a second place in the same pool
	var decided orchestrator.Decision
	step, err := store.Repeat(ctx, tenantID, c.machine, a.Investigation, func(ctx context.Context, correlationID string) (investigations.RepeatStep, error) {
		next, held, err := c.nextStep(ctx, tenantID, correlationID, a, kind)
		if err != nil || next.GaveUp == 0 {
			return next, err
		}
		if unknown != nil {
			return investigations.RepeatStep{}, unknown
		}
		if held != "" {
			decided = failedDecision(held, a.IntentRef)
			return next, nil
		}
		decided, err = c.decideFailed(ctx, who, a)
		return next, err
	})
	if errors.Is(err, orchestrator.ErrStaleVersion) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if c.log != nil && step.Repeat > 0 { // an operator reads from it how long the person has been without an answer
		c.log.Warn("waits: an evaluation did not end and is run again", "investigation_id", a.Investigation.ID, "since", a.Triggered.Format(time.RFC3339), "repeat", step.Repeat)
	}
	if c.log != nil && step.GaveUp > 0 {
		c.log.Warn("waits: the last repeat of an evaluation failed and a person is needed", "investigation_id", a.Investigation.ID, "since", a.Triggered.Format(time.RFC3339), "repeats", step.GaveUp)
	}
	if step.GaveUp > 0 {
		if err := c.handoffs.StartHandoff(telemetry.WithCorrelation(ctx, a.CorrelationID), who, escalatingNow(a.Investigation), decided, ""); err != nil {
			c.failed(a.Investigation.ID, err) // the action is ESCALATING and its decision is on the Record: a later round starts the handoff (startOwed)
		}
	}
	return step.Repeat > 0, nil
}

// nextStep judges from the Record, while the row is locked, what follows. A conversation that spent a grant is recovery's or a person's (INV-07). The last repeat is only called failed by the process that ran
// it, or once nobody can be running it any more. held is Trust's decision when the Record has it already, from a process that stopped before the move: it stands, whatever pack or number is loaded now (INV-21).
func (c *waitContinuation) nextStep(ctx context.Context, tenantID, correlationID string, a investigations.About, kind claimKind) (step investigations.RepeatStep, held string, err error) {
	none := investigations.RepeatStep{}
	rows, err := c.rows.Chain(ctx, tenantID)
	if err != nil {
		return none, "", err
	}
	made, err := investigations.RepeatsOf(rows, a.Investigation)
	if err != nil {
		return none, "", err
	}
	stated := 0
	if c.repeats != nil {
		stated = c.repeats(tenantID, a.IntentNode)
	}
	if made > 0 {
		if held, err = failedSinceRepeat(rows, a.Investigation.ID, correlationID); err != nil {
			return none, "", err
		}
	}
	last := made > 0 && (made >= stated || held != "")
	err = stoppedIn(rows, c.clock.Now(), c.run, correlationID)
	switch {
	case errors.Is(err, slotanswer.ErrSuperseded):
		return none, "", nil
	case errors.Is(err, errAnswerInFlight):
		if kind == claimStill || (kind == claimOwed && last) {
			return none, "", nil
		}
	case err != nil:
		return none, "", err
	}
	if last {
		return investigations.RepeatStep{GaveUp: made}, held, nil
	}
	if kind == claimEnded {
		return none, "", nil
	}
	return investigations.RepeatStep{Repeat: made + 1}, "", nil
}

// giveUpAfterLast escalates at once when the evaluation that failed here was the last repeat. A process that is stopping leaves it to the next one's rounds, so its stop is not held longer by it.
func (c *waitContinuation) giveUpAfterLast(tenantID string, a investigations.About) {
	c.mu.Lock()
	shut := c.shut
	c.mu.Unlock()
	if shut {
		return
	}
	if _, err := c.claim(c.base, tenantID, a, claimEnded); err != nil {
		c.failed(a.Investigation.ID, err)
	}
}

// repeatLimits reads the number each pack states, once, at the start: the one of the pack that declares the intent and, for an intent no pack declares, the least any pack of the tenant states (as A1972 has it
// for the lifetimes). 0 is no number: a pack that states none, one whose limits cannot be read, and a tenant with no pack.
func repeatLimits(in clarificationsIn) func(tenantID, intentNode string) int {
	if in.Router == nil {
		n := statedRepeats(in.Verified)
		return func(string, string) int { return n }
	}
	type numbers struct {
		byRef map[string]int
		least int
	}
	byTenant := map[string]numbers{}
	for tenant, routes := range in.Router.tenants {
		of := numbers{byRef: map[string]int{}}
		for ref, rp := range routes.packs {
			n := 0
			if rp.Pack != nil {
				n = statedRepeats(packload.Pack{Pack: rp.Pack.PackBytes(), Limits: rp.Pack.LimitsFiles()})
			}
			if len(of.byRef) == 0 || n < of.least {
				of.least = n
			}
			of.byRef[ref] = n
		}
		byTenant[tenant] = of
	}
	return func(tenantID, intentNode string) int {
		if ref, declared := in.Router.tenants[tenantID].nodes[intentNode]; declared {
			return byTenant[tenantID].byRef[ref]
		}
		return byTenant[tenantID].least
	}
}

func statedRepeats(p packload.Pack) int {
	limits, _, err := trustLimitsOf(p)
	if err != nil {
		return 0
	}
	n, _, _ := limits.FailedEvaluationRepeats() // limits that did load
	return n
}
