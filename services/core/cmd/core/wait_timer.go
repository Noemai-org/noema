package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator/investigations"
	"github.com/Noemai-org/noema/services/core/workflows"
)

// wait_timer.go gives the timer of compose_lapses.go the time of a WAIT (OUT-04; REQ-RES-005, REQ-EXE-006; INV-30). It is the same workflow, the same two activities and the same start: a wait for a person and a
// wait for a time differ only in what is due and in what applying it does. An answer never applies a wait's time (CatchUp asks the clarification rules alone): a person who writes goes first.

// waitDue is the action the timer names for a wait whose time has come.
const waitDue = "REEVALUATE"

// NextLapse implements workflows.LapseReader: a WAITING investigation has its decision's time, every other one what the clarification rules say.
func (l *clarificationLapses) NextLapse(ctx context.Context, tenantID, investigationID string) (workflows.LapseDue, error) {
	if l.waits == nil {
		return l.nextQuestionLapse(ctx, tenantID, investigationID)
	}
	if a, due, err := l.waits.due(ctx, tenantID, investigationID); err != nil || a.Investigation.State == "WAITING" {
		return due, err
	}
	if _, asks := l.tenants[tenantID]; !asks {
		return workflows.LapseDue{}, nil // the investigation left its wait, and a tenant that asks no question has nothing else due
	}
	return l.nextQuestionLapse(ctx, tenantID, investigationID)
}

// ApplyLapse implements workflows.LapseApplier.
func (l *clarificationLapses) ApplyLapse(ctx context.Context, tenantID, investigationID, action string) (workflows.LapseApplied, error) {
	if action != waitDue || l.waits == nil {
		return l.applyQuestionLapse(ctx, tenantID, investigationID, action)
	}
	applied, err := l.waits.expire(ctx, tenantID, investigationID)
	return workflows.LapseApplied{Action: action, Applied: applied}, err
}

// due reads the investigation and, when it is WAITING, the time its decision named. One that spent a grant has nothing due: it is a person's.
func (c *waitContinuation) due(ctx context.Context, tenantID, investigationID string) (investigations.About, workflows.LapseDue, error) {
	store, err := c.stores.For(tenantID)
	if err != nil {
		return investigations.About{}, workflows.LapseDue{}, err
	}
	a, err := store.AboutOf(ctx, tenantID, investigationID)
	if err != nil || a.Investigation.State != "WAITING" {
		return a, workflows.LapseDue{}, err
	}
	if spent, err := c.spent(ctx, tenantID, a.CorrelationID); err != nil || spent {
		return a, workflows.LapseDue{}, err
	}
	if a.WaitUntil.IsZero() {
		return a, workflows.LapseDue{}, nil // no other time is taken in its place: a notice or a person ends this wait
	}
	return a, workflows.LapseDue{Action: waitDue, DueAt: a.WaitUntil}, nil
}

// expire ends the wait when its time has come by the core's own clock, judged again from Postgres and never from the timer (INV-30).
func (c *waitContinuation) expire(ctx context.Context, tenantID, investigationID string) (bool, error) {
	a, due, err := c.due(ctx, tenantID, investigationID)
	if err != nil || due.Action == "" || due.DueAt.After(c.clock.Now()) {
		return false, err
	}
	return c.begin(ctx, tenantID, a, investigations.CauseDeadline, "")
}

// rearmWaits starts the timer of every WAITING investigation, when the process starts.
func (l *clarificationLapses) rearmWaits(ctx context.Context) {
	if l.waits == nil {
		return
	}
	for _, tenant := range l.waits.tenants() {
		store, err := l.waits.stores.For(tenant)
		if err != nil {
			l.warn("waiting_not_read")
			continue
		}
		rctx, cancel := context.WithTimeout(ctx, l.bound)
		rows, err := store.WaitingForATime(rctx, tenant)
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				l.warn("waiting_not_read")
			}
			continue
		}
		for _, a := range rows {
			if ctx.Err() != nil {
				return
			}
			if a.WaitUntil.IsZero() {
				l.warn("wait_without_a_time")
			}
			l.Waits(ctx, tenant, a.Investigation.ID, a.Investigation.Version)
		}
	}
}
