package intake

// EXE-05 (REQ-EXE-009, REQ-RCV-001; INV-03, INV-37, AGENT-08; PERD 30.2; SYNTHETIC): Trust allows no write whose effect slot an earlier write holds. T12 asks for the plan's own step.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

type slotsFake struct {
	held  bool
	err   error
	asked [][3]string
}

func (s *slotsFake) Held(_ context.Context, tenant, capability, target string) (bool, error) {
	s.asked = append(s.asked, [3]string{tenant, capability, target})
	return s.held, s.err
}

func slotEv(t *testing.T, s *slotsFake) *evaluation {
	t.Helper()
	ev, f := governedEv(t, nil)
	ev.svc.Governed = nil
	f.dispatch = DispatchCount{Used: 1, Limit: 2}
	ev.svc.Slots = s
	return ev
}

func TestAWriteWhoseSlotIsHeldIsEscalatedWithBudgetLeft(t *testing.T) {
	s := &slotsFake{held: true}
	ev := slotEv(t, s)
	d, trace := run(t, ev, decide.T12Clocks)
	stopped(t, "a held slot", d, trace, decide.T12Clocks, decide.Escalate, []string{"INSUFFICIENT_EVIDENCE"}, escalateAtT12)
	if len(s.asked) != 1 || s.asked[0] != [3]string{ev.req.Session.TenantID, gCap, gTarget} {
		t.Fatalf("asked %v; want the session's tenant and the plan's one step", s.asked)
	}
	if ev.late.governedEscalate {
		t.Error("the handoff of a write no gate governs is marked Record-only")
	}
	ev = slotEv(t, s)
	ev.late.governedWrite = true
	run(t, ev, decide.T12Clocks)
	if !ev.late.governedEscalate {
		t.Error("the handoff of a governed write is not marked Record-only (A1436)")
	}
}

func TestAFreeSlotLetsTheWriteGoOn(t *testing.T) {
	_, trace := run(t, slotEv(t, &slotsFake{}), decide.T12Clocks)
	wentOn(t, "a free slot", trace, decide.T12Clocks)
}

func TestASlotThatCannotBeReadFailsClosed(t *testing.T) {
	d, trace := run(t, slotEv(t, &slotsFake{err: errors.New("synthetic")}), decide.T12Clocks)
	failedClosed(t, "an unreadable slot", d, trace, decide.T12Clocks)
}

// noPlanHeld is a planner that cannot answer.
type noPlanHeld struct{}

func (noPlanHeld) Plan(context.Context, PlanRequest) (Plan, error) {
	return Plan{}, errors.New("synthetic")
}

func TestAReadAsksNoSlot(t *testing.T) {
	s := &slotsFake{held: true}
	ev := slotEv(t, s)
	ev.late.needsWrite = false
	ev.svc.Ports.Planner = noPlanHeld{} // a read has no plan to ask for here
	_, trace := run(t, ev, decide.T12Clocks)
	wentOn(t, "a read", trace, decide.T12Clocks)
	if len(s.asked) != 0 {
		t.Fatalf("asked %v", s.asked)
	}
}
