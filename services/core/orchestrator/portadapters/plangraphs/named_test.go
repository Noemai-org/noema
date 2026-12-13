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
