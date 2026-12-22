package trustport_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/registry"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type graphsInvalid struct{}

func (graphsInvalid) Graph(_ context.Context, _ intake.PlanRequest) (trustport.PlanGraph, error) {
	return trustport.PlanGraph{}, trustport.ErrPlanGraphInvalid
}

// SYNTHETIC fixtures only (AGENT-25). A1264: a refused plan names which refusal it is and stays an ErrPlanInvalid. Proves REQ-TRU-002.
func TestAPlannerRefusalNamesItsReason(t *testing.T) {
	reg := trustport.PlannerAdapter{Registry: &registry.Registry{}, Graphs: graphsInvalid{}}
	_, err := reg.Plan(ctx(t), intake.PlanRequest{})
	var why interface{ PlanReason() string }
	if !errors.Is(err, intake.ErrPlanInvalid) || !errors.As(err, &why) || why.PlanReason() != "graph_invalid" {
		t.Fatalf("%v", err)
	}
}
