package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/outcome/postremedy"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

type refusalsIn struct{}

// composeRefusals is not built yet (A2156).
func composeRefusals(refusalsIn, *intake.Service, orchestrator.Trust) (*trustport.RefusalAdapter, orchestrator.Trust, error) {
	return nil, nil, nil
}

type refusalPeriods interface {
	SweepDue(ctx context.Context, tenantID string, limit int) error
}

func withRefusals(sweep postremedy.SweepFunc, _ refusalPeriods, _ int) postremedy.SweepFunc {
	return sweep
}
