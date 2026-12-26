package main

import (
	"context"
	"log/slog"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/platform/crypto"
)

// reportingBinder logs which clause of E5's binding of a grant to its stored plan step does not hold (diagnostic only, A1405): clause names and true or false, never a hash, identifier or value
// (AGENT-13). It changes no answer: the step and the error are the inner binder's, unchanged, and the controller still decides.
type reportingBinder struct {
	controller.Binder
	log *slog.Logger
}

func (r reportingBinder) Plan(ctx context.Context, g controller.Grant) (controller.PlanStep, error) {
	step, err := r.Binder.Plan(ctx, g)
	if err != nil || r.log == nil {
		return step, err
	}
	h, herr := crypto.HashOf(step.Params)
	planOK, stepOK, capOK, paramsOK := step.PlanHash == g.PlanHash, step.Step == g.PlanStep, step.CapabilityID == g.CapabilityID, herr == nil && h == g.ParamsHash
	tierOK := (!step.GovernedWrite && step.MinConnectorTier == "") || (step.ConnectorRef != "" && step.ConnectorCommand != "" && step.MinConnectorTier != "")
	slotOK := !step.GovernedWrite || (g.SlotKey != "" && g.SlotEpoch >= 1)
	if planOK && stepOK && capOK && paramsOK && tierOK && slotOK && step.Registered && !step.Prohibited && step.AdapterExists {
		return step, err
	}
	r.log.Warn("plan binding does not hold", "plan_hash_equal", planOK, "step_equal", stepOK, "capability_equal", capOK, "params_hash_equal", paramsOK,
		"registered", step.Registered, "prohibited", step.Prohibited, "adapter_exists", step.AdapterExists, "governed_write", step.GovernedWrite,
		"connector_ref_set", step.ConnectorRef != "", "connector_command_set", step.ConnectorCommand != "", "min_tier_set", step.MinConnectorTier != "", "slot_ok", slotOK)
	return step, err
}
