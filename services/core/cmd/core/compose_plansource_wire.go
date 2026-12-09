package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/ledger"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/plangraphs"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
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

// planSourceOver composes the plan source of the write path (A868, A891, A1046). It is the same adapter Trust plans with (A868): the pack's node plans, the admitted-intent reader and the
// stored-document reader are Trust's own adapters, but over the tenants' Execution logins, which read the admitted-intent store as that tenant (migration 0026), so the recomputed plan
// is the plan the decision pinned. The inputs the decision pinned are read as the tenant's Execution login (migration 0058); the step's facts come from the pack's descriptors at v3.
// An absent part gives no source and is named, in fixed text; a negative bound and a pack that cannot give its parts are errors.
func planSourceOver(in planSourceIn) (ledger.PlanSource, []string, error) {
	if in.TextBound < 0 {
		return nil, nil, errors.New("cmd/core: the plan source's slot-text bound is not a positive number")
	}
	var missing []string
	for _, need := range []struct {
		absent bool
		text   string
	}{{in.Pack == nil, needPack}, {len(in.Pools) == 0, needExecutionLogins}, {in.ReadTimeout <= 0, needPlanReadBound}, {in.TextBound == 0, needPlanTextBound}} {
		if need.absent {
			missing = append(missing, need.text)
		}
	}
	if len(missing) > 0 {
		return nil, missing, nil
	}
	descriptors, ok := in.Pack.DescriptorsV3()
	if !ok {
		return nil, []string{needV3Descriptors}, nil
	}
	facts, err := stepFactsFromDescriptors(descriptors)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the pack's descriptors: %w", err)
	}
	reg, err := in.Pack.Registry()
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the capability registry: %w", err)
	}
	plans, err := in.Pack.NodePlans()
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the pack's node plans: %w", err)
	}
	pools := trustport.PoolsOf(in.Pools)
	intents, err := trustport.NewStoredIntents(pools, in.Pack.PackBytes(), in.ReadTimeout) // the Pack is the one source of the pack's bytes (A548, INV-16)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the admitted-intent reader: %w", err)
	}
	docs, err := newPoolDocuments(pools, in.ReadTimeout)
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the document reader: %w", err)
	}
	reasons, err := in.Pack.CaseReasons()
	if err != nil {
		return nil, nil, fmt.Errorf("cmd/core: the plan source: the pack's case reasons: %w", err)
	}
	inputs := planInputsOver(in.Pools)
	if inputs == nil {
		return nil, []string{needExecutionLogins}, nil
	}
	graphs := plangraphs.Adapter{Pack: packPlanGraphs{plans: plans}, Intents: storedSlots{Intents: intents, Docs: docs}, Contexts: planContextsFromRequest{}, MaxTextBytes: in.TextBound}
	return planSource{Inputs: inputs, Graphs: graphs, Registry: reg, Facts: facts, Reasons: reasons}, nil, nil
}
