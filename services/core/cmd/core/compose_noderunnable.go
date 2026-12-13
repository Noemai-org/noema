package main

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnableport"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// plugIntentNodeRunnable gives the Trust service the port that answers the first evaluation of a write (A1264, A511): which steps of the intent node's own action graph may run now. The
// service had none, so a first evaluation of a write asked the planner for no capability. The node's graph is the pack's, by the id its plan names; a node with no plan has no graph, and
// the port then fails (never "none", never "all"). A service that already has the port keeps it, and a missing service or pack is left alone.
func plugIntentNodeRunnable(svc *intake.Service, pack *trustpack.Pack, policyFacts intakeadapters.FactSource) error {
	if svc == nil || pack == nil || svc.Runnable != nil {
		return nil
	}
	plans, err := pack.NodePlans()
	if err != nil {
		return fmt.Errorf("cmd/core: the worker: the node plans: %w", err)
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
		return fmt.Errorf("cmd/core: the worker: the intent node facts: %w", err)
	}
	svc.Runnable = classedRunnable{runnableport.Adapter{Graphs: graphs, Facts: runnableport.FactsAdapter{Graph: facts}}}
	return nil
}
