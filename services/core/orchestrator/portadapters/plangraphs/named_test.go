package plangraphs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type ctxFails struct{ err error }

func (c ctxFails) PlanContext(context.Context, intake.PlanRequest) (plangraphs.PlanContext, error) {
	return plangraphs.PlanContext{}, c.err
}

// SYNTHETIC fixtures only (AGENT-25). A1264: a dependency failure of the plan context stays a dependency failure and carries no refusal name. Proves REQ-TRU-002.
func TestADependencyFailureIsNotNamedAsARefusal(t *testing.T) {
	boom := errors.New("down")
	_, err := plangraphs.Adapter{Contexts: ctxFails{err: boom}}.Graph(context.Background(), intake.PlanRequest{})
	var why interface{ PlanReason() string }
	if !errors.Is(err, boom) || errors.Is(err, trustport.ErrPlanGraphInvalid) || errors.As(err, &why) {
		t.Fatalf("%v", err)
	}
}

// A1267: a read that names no runnable capability gets its graph version and no step. Proves REQ-TRU-002, INV-16.
func TestAReadThatNamesNoCapabilityGetsItsGraphVersionAndNoStep(t *testing.T) {
	_, a := build(packGraph(plangraphs.ParamSpec{Name: "x", Kind: "TEXT"}), intent())
	r := req()
	r.WriteRequired = false
	g, err := a.GraphWith(context.Background(), r, plangraphs.PlanContext{})
	if err != nil || g.GraphVersion == "" || len(g.Steps) != 0 {
		t.Fatalf("read: %+v %v", g, err)
	}
}

// A1267: a write that names no runnable capability is still refused. Proves REQ-TRU-002, INV-16.
func TestAWriteThatNamesNoCapabilityIsStillRefused(t *testing.T) {
	_, a := build(packGraph(plangraphs.ParamSpec{Name: "x", Kind: "TEXT"}), intent())
	r := req()
	r.WriteRequired = true
	if _, err := a.GraphWith(context.Background(), r, plangraphs.PlanContext{}); !errors.Is(err, plangraphs.ErrNoRunnable) {
		t.Fatalf("write with none named: %v", err)
	}
}
