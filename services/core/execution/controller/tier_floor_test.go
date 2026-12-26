package controller_test

// EXE-16, OD-P-341 (A1071; REQ-EXE-010, REQ-EXE-011; INV-03, AGENT-08, AGENT-16; SYNTHETIC): a step that is no governed write, whose capability declares the minimum tier of its connector, is dispatched
// only through a connector whose current, signed qualification is at or above that minimum. It is read at bind (E5) and again at E7, as for a governed write.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/connector"
	"github.com/Noemai-org/noema/services/core/execution/controller"
)

// floored is a Binder whose step is no governed write and declares the minimum tier.
type floored struct {
	*World
	min  string
	drop func(*controller.PlanStep)
}

func (f floored) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	p, err := f.World.Plan(ctx, g)
	p.ConnectorRef, p.ConnectorCommand, p.MinConnectorTier = "sim-conn", "sim.cmd.create_case", f.min
	if f.drop != nil {
		f.drop(&p)
	}
	return p, err
}

func floorWorld(t *testing.T, min string) (*World, *controller.Controller, controller.SignedGrant) {
	t.Helper()
	w, c, g := setup(t)
	c.Quals, c.Bind = w, floored{World: w, min: min}
	return w, c, g
}

func TestAStepWithAMinimumTierIsDispatchedOnlyAtOrAboveIt(t *testing.T) {
	for name, tc := range map[string]struct {
		min  string
		qual func(*World) *connector.Qualification
		want connector.Reason // "" is dispatched
	}{
		"A for a minimum of A":  {"A", func(w *World) *connector.Qualification { return qual(connector.TierA, w, time.Hour) }, ""},
		"A for a minimum of B":  {"B", func(w *World) *connector.Qualification { return qual(connector.TierA, w, time.Hour) }, ""},
		"B for a minimum of B":  {"B", func(w *World) *connector.Qualification { return qual(connector.TierB, w, time.Hour) }, ""},
		"B for a minimum of A":  {"A", func(w *World) *connector.Qualification { return qual(connector.TierB, w, time.Hour) }, connector.ReasonTierBelow},
		"C for a minimum of B":  {"B", func(w *World) *connector.Qualification { return qual(connector.TierC, w, time.Hour) }, connector.ReasonTierC},
		"C for a minimum of C":  {"C", func(w *World) *connector.Qualification { return qual(connector.TierC, w, time.Hour) }, connector.ReasonTierC},
		"no record":             {"B", func(*World) *connector.Qualification { return nil }, connector.ReasonMissing},
		"a record that expired": {"B", func(w *World) *connector.Qualification { return qual(connector.TierA, w, 0) }, connector.ReasonExpired},
		"a tier nobody knows":   {"B", func(w *World) *connector.Qualification { return qual("Z", w, time.Hour) }, connector.ReasonUnknownTier},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := floorWorld(t, tc.min)
			w.setQual(tc.qual(w))
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if out.Receipt == nil || out.Void != "" || len(w.QualReads) != 2 {
					t.Fatalf("%+v reads %d; want a dispatch, with the qualification read at bind and at E7", out, len(w.QualReads))
				}
				if len(w.SpendCmds) != 1 || w.SpendCmds[0].GovernedWrite || w.SpendCmds[0].Facts != nil {
					t.Fatalf("spend %+v: a step that is no governed write reserves no slot and records no slot facts", w.SpendCmds)
				}
				return
			}
			if out.Void != controller.VoidBindingMismatch || out.Receipt != nil || out.Connector.Reason != tc.want || len(w.QualReads) != 1 {
				t.Fatalf("%+v reads %d; want a refusal at bind for %s", out, len(w.QualReads), tc.want)
			}
			nothingWritten(t, w, name)
		})
	}
}

func TestAMinimumTierThatIsLostAfterBindRefusesTheWriteAtE7(t *testing.T) {
	w, c, g := floorWorld(t, "B")
	w.setQual(qual(connector.TierB, w, time.Hour))
	c.Boundary = func(p controller.Point) error {
		if p == controller.PointAfterE6 {
			w.setQual(qual(connector.TierC, w, time.Hour))
		}
		return nil
	}
	out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
	if err != nil || out.Void != controller.VoidStateChanged || out.Receipt != nil || out.Connector.Reason != connector.ReasonTierC {
		t.Fatalf("%+v %v", out, err)
	}
	nothingWritten(t, w, "a tier lost after bind")
}

func TestAMinimumTierThatCannotBeCheckedNeverDispatches(t *testing.T) { // INV-03: fail closed
	for name, mut := range map[string]func(*World, *controller.Controller){
		"no reader of qualifications": func(_ *World, c *controller.Controller) { c.Quals = nil },
		"an unknown minimum":          func(w *World, c *controller.Controller) { c.Bind = floored{World: w, min: "b"} },
		"no connector": func(w *World, c *controller.Controller) {
			c.Bind = floored{World: w, min: "B", drop: func(p *controller.PlanStep) { p.ConnectorRef = "" }}
		},
		"no command": func(w *World, c *controller.Controller) {
			c.Bind = floored{World: w, min: "B", drop: func(p *controller.PlanStep) { p.ConnectorCommand = "" }}
		},
	} {
		t.Run(name, func(t *testing.T) {
			w, c, g := floorWorld(t, "B")
			w.setQual(qual(connector.TierA, w, time.Hour))
			mut(w, c)
			out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID)
			if err != nil || out.Void != controller.VoidBindingMismatch || out.Receipt != nil {
				t.Fatalf("%+v %v", out, err)
			}
			nothingWritten(t, w, name)
		})
	}
	w, c, g := floorWorld(t, "B")
	c.Quals = unreadable{}
	if out, err := c.Execute(ctx(t), TenantID, g.Grant.GrantID); err == nil || out.Receipt != nil {
		t.Fatalf("a read that fails: %+v %v; want an error and no write", out, err)
	}
	nothingWritten(t, w, "a read that fails")
}

type unreadable struct{}

func (unreadable) Qualification(context.Context, string, string, string) (*connector.Qualification, error) {
	return nil, errors.New("the store cannot be read")
}

func TestTheGateReportsAnExpiredQualificationAsNotCurrent(t *testing.T) { // A1662: the facts are what was read, never a default
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	check := controller.TierCheck{ConnectorRef: "sim-conn", Command: "sim.cmd", Min: connector.TierB, Need: connector.NeedApproved, Correction: true}
	v, f := check.Judge(&connector.Qualification{Tier: connector.TierA, ExpiresAt: now}, now)
	if v.Reason != connector.ReasonExpired || f != (controller.DispatchFacts{Mode: "APPROVED", QualifiedTier: "A", Correction: true}) {
		t.Errorf("%+v %+v; want an expired refusal, with the tier read and not current", v, f)
	}
}
