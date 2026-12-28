package main

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnable"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnableport"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// plugRunnable plugs the port that answers which steps of an intent node's own action graph may run now, for the pack of the build and for each pack of a tenant's set (GW1, A1359). Without Trust, the
// verified pack or the policy facts there is nothing to answer from and the service keeps no port: a write then has no step that may run, and none is planned (INV-03).
func plugRunnable(d composeDeps, env Env, c Components, parts TrustParts) error {
	if parts.Service == nil || d.Pack == nil || c.PolicyFacts == nil {
		return nil
	}
	pack, err := d.Pack(env)
	if err != nil || pack == nil {
		return nil // the pack's own gap is named where the pack is read
	}
	if err := plugIntentNodeRunnable(parts.Service, pack, c.PolicyFacts); err != nil {
		return err
	}
	if c.packRoutes == nil || parts.Service.Runnable == nil {
		return nil
	}
	routed, err := routedNodeRunnables(c.packRoutes, c.packFacts, parts.Service.Runnable)
	if err != nil {
		return err
	}
	parts.Service.Runnable = routed
	return nil
}

// graphConditions is every predicate of a graph: node preconditions and edge conditions.
func graphConditions(g runnable.Graph) []string {
	var out []string
	for _, n := range g.Nodes {
		out = append(out, n.Preconditions...)
	}
	for _, e := range g.Edges {
		if e.Condition != "" {
			out = append(out, e.Condition)
		}
	}
	return out
}

// plugIntentNodeRunnable gives the Trust service the port that answers the first evaluation of a write (A1264, A511): which steps of the intent node's own action graph may run now. The
// service had none, so a first evaluation of a write asked the planner for no capability. The node's graph is the pack's, by the id its plan names; a node with no plan has no graph, and
// the port then fails (never "none", never "all"). A service that already has the port keeps it, and a missing service or pack is left alone.
func plugIntentNodeRunnable(svc *intake.Service, pack *trustpack.Pack, policyFacts intakeadapters.FactSource) error {
	if svc == nil || pack == nil || svc.Runnable != nil {
		return nil
	}
	r, err := nodeRunnable(pack, policyFacts)
	if err != nil {
		return err
	}
	svc.Runnable = r
	return nil
}

// nodeRunnable answers the first evaluation of a write over one pack's graphs and the fact source its policies read.
func nodeRunnable(pack *trustpack.Pack, policyFacts intakeadapters.FactSource) (intake.Runnable, error) {
	plans, err := pack.NodePlans()
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the runnable steps: the node plans: %w", err)
	}
	graphs := runnableport.PackGraphs{Pack: pack, GraphID: func(node string) (string, bool) {
		np, ok := plans[node]
		return np.GraphID, ok && np.GraphID != ""
	}}
	conditions := func(ctx context.Context, tenantID, node string) ([]string, error) {
		g, err := graphs.GraphOf(ctx, tenantID, node)
		if err != nil {
			return nil, err
		}
		return graphConditions(g), nil
	}
	facts, err := intakeadapters.NewGraphFacts(pack.PackBytes(), conditions, policyFacts)
	if err != nil {
		return nil, fmt.Errorf("cmd/core: the runnable steps: the intent node facts: %w", err)
	}
	return classedRunnable{runnableport.Adapter{Graphs: graphs, Facts: runnableport.FactsAdapter{Graph: facts}}}, nil
}

// routedRunnable asks the pack of the tenant's set that declares the intent node (GW1, A1359), with that pack's own fact source. A tenant with no set is answered by the single pack's; a node no pack
// of the tenant's set declares, or a pack with no runnable of its own, is an error, never "none" and never "all".
type routedRunnable struct {
	router *packRouter
	byRef  map[string]intake.Runnable
	single intake.Runnable
}

var _ intake.Runnable = routedRunnable{}

func (r routedRunnable) Runnable(ctx context.Context, q intake.RunnableQuery) ([]string, error) {
	if q.TenantID == "" || !r.router.hasSet(q.TenantID) {
		return r.single.Runnable(ctx, q)
	}
	rp, err := r.router.PackOfNode(q.TenantID, q.IntentNode)
	if err != nil {
		return nil, err
	}
	own, ok := r.byRef[rp.Ref]
	if !ok {
		return nil, errPackRunnableNotBuilt
	}
	return own.Runnable(ctx, q)
}

// routedNodeRunnables is the routed runnable over every pack of every tenant's set that has a graph of its own and a policy fact source.
func routedNodeRunnables(router *packRouter, facts map[string]intakeadapters.FactSource, single intake.Runnable) (intake.Runnable, error) {
	by := map[string]intake.Runnable{}
	for _, tr := range router.tenants {
		for ref, rp := range tr.packs {
			if _, done := by[ref]; done || rp.Pack == nil || facts[ref] == nil {
				continue
			}
			r, err := nodeRunnable(rp.Pack, facts[ref])
			if err != nil {
				return nil, err
			}
			by[ref] = r
		}
	}
	return routedRunnable{router: router, byRef: by, single: single}, nil
}
