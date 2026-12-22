package controller_test

// UND-GW1, A1662 (record-event.v4 minor 4.6; REQ-EXE-010; INV-32, INV-34): the spend of a governed write carries what the tier gate read at E7, the gate's need (AUTONOMOUS, or APPROVED after a
// recorded approval), the tier of the qualification it read and whether that qualification was unexpired, and the descriptor's correction flag. The spend records them on
// EFFECT_SLOT_DISPATCHED. A step that is not a governed write carries none. SYNTHETIC data only.

import (
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

func spentFacts(t *testing.T, w *World) *controller.DispatchFacts {
	t.Helper()
	if len(w.SpendCmds) != 1 {
		t.Fatalf("spend commands %d, want 1", len(w.SpendCmds))
	}
	return w.SpendCmds[0].Facts
}

func TestAnAutonomousTierAWriteCarriesTheGatesReadToTheSpend(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	g := autonomousGrant(w)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if f := spentFacts(t, w); f == nil || *f != (controller.DispatchFacts{Mode: "AUTONOMOUS", QualifiedTier: "A", QualificationCurrent: true}) {
		t.Fatalf("facts %+v", f)
	}
}

func TestAnApprovedTierBWriteCarriesApprovedAndTierB(t *testing.T) {
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierB, w, time.Hour)
	w.MinTier = "B"
	g := approvedGrant(w)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if f := spentFacts(t, w); f == nil || *f != (controller.DispatchFacts{Mode: "APPROVED", QualifiedTier: "B", QualificationCurrent: true}) {
		t.Fatalf("facts %+v", f)
	}
}

func TestACompensatingStepCarriesTheCorrectionFlag(t *testing.T) { // the descriptor's archetype, set on the plan step
	w, c := tierWorld(t, nil)
	w.Qual = qual(connector.TierA, w, time.Hour)
	c.Bind = stepWithout{World: w, drop: func(p *controller.PlanStep) { p.Correction = true }}
	g := autonomousGrant(w)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if f := spentFacts(t, w); f == nil || !f.Correction {
		t.Fatalf("facts %+v: the correction flag is not carried", f)
	}
}

func TestAWriteThatIsNotGovernedCarriesNoFacts(t *testing.T) {
	w := NewWorld([]byte("synthetic-simulation-key-not-a-secret"))
	c := controllerFor(w, nil)
	now := w.Clock.Now()
	g := w.IssueGrant(1, now.Add(-time.Minute), now.Add(10*time.Minute))
	w.Store(g)
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err != nil || out.Receipt == nil {
		t.Fatalf("%+v %v", out, err)
	}
	if f := spentFacts(t, w); f != nil {
		t.Fatalf("facts %+v on a write that is not governed", f)
	}
}
