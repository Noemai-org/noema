package main

import (
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

const (
	needExecutionLogins = "the tenants' Execution logins"
	needPlanReadBound   = "the plan source's read bound (" + EnvTrustDBTimeout + ", required, no default)"
	needV3Descriptors   = "the pack's capability descriptors at v3 (a pack.v2)"
)

// planSourceIn is what the plan source is composed from.
type planSourceIn struct {
	Pack        *trustpack.Pack
	Pools       map[string]*pgxpool.Pool
	ReadTimeout time.Duration
	TextBound   int
}

// planSourceOver is not built yet.
func planSourceOver(planSourceIn) (ledger.PlanSource, []string, error) { return nil, nil, nil }
