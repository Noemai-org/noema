package main

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/edge"
	"github.com/Noemai-org/noema/services/core/edge/agentkeys"
)

// proposalRoutes is a red stub.
func proposalRoutes(Components) []edge.Route { return nil }

// proposalLimits is a red stub.
func proposalLimits(Env) (int64, time.Duration, error) { return 0, 0, nil }

// tenantAgentKeys is a red stub.
type tenantAgentKeys struct{ r *agentkeys.Reloader }

func seedAgentKeys(ctx context.Context, r *agentkeys.Reloader, tenants []string, seed func(context.Context, string) error) *tenantAgentKeys {
	return &tenantAgentKeys{r: r}
}

func (k *tenantAgentKeys) Current(ctx context.Context, tenant string) (*agentkeys.List, error) {
	return k.r.Current(ctx, tenant)
}

func (k *tenantAgentKeys) DelegationStatus(ctx context.Context, tenant, ref, capability string, now time.Time) (bool, bool) {
	return k.r.DelegationStatus(ctx, tenant, ref, capability, now)
}

func (k *tenantAgentKeys) Settle(ctx context.Context, tenant string) { k.r.Settle(ctx, tenant) }
