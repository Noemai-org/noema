package main

import (
	"context"
	"errors"
)

// compose_plansource_pg.go is the SQL reader of the plan source's pinned inputs (STM-01; A917, A868, interim; REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001; INV-03, INV-12, INV-17, INV-18).

// errPlanInputsRead is returned for a decision whose pins cannot be read; the text is fixed and carries no value.
var errPlanInputsRead = errors.New("cmd/core: the decision's plan inputs cannot be read")

type pgPlanInputs struct{ pools map[string]rowQuerier }

var _ planInputsReader = pgPlanInputs{}

// Inputs is not built yet.
func (pgPlanInputs) Inputs(context.Context, string, string) (planInputs, error) {
	return planInputs{}, errPlanInputsRead
}

// planInputsOver builds the reader over the Execution pools of the tenants.
func planInputsOver(pools map[string]rowQuerier) planInputsReader { return pgPlanInputs{pools: pools} }
