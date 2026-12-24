package main

import (
	"context"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/resume"
)

// followups.go: the shape only, so that the tests compile; nothing of a follow-up is built yet (INP-01, A1973).

const contradictsPriorTurn = "CONTRADICTS_PRIOR_TURN"

func contradictionFlagOf([]byte) (string, error) { return "", nil }

type tenantPriors map[string]resume.Resolver

func (p tenantPriors) PriorOf(context.Context, orchestrator.Session, string) (intentstore.Admitted, error) {
	return intentstore.Admitted{}, ErrNoInterpreterForTenant
}

func buildFollowUps(c Components, _ *gatewayService, _ *orchestrator.WriteRunner) (Components, []string) {
	return c, nil
}
