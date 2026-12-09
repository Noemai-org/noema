package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// compose_plansource_pg.go is the SQL reader of the plan source's pinned inputs (STM-01; A917, A868, interim; REQ-STM-001, REQ-EXE-001, REQ-PLN-002, REQ-DATA-001; INV-03, INV-12, INV-17, INV-18).
// It reads, as the tenant's own Execution login (the database binds the tenant to the login; migration 0012 grants Execution its read of `decision_record`, migration 0026 its read of
// `admitted_intent` and migration 0058 its read of `decision_plan_inputs`), the pins the decision's document carries, the plan inputs Trust stored in the decision's transaction, and the
// admitted intent the decision names by its hash. It holds no number and no default: what is absent is left empty, and the plan source refuses an empty member by name (holdsPins).

// errPlanInputsRead is returned for a decision whose pins cannot be read; the text is fixed and carries no value.
var errPlanInputsRead = errors.New("cmd/core: the decision's plan inputs cannot be read")

// pgPlanInputs is planInputsReader over the per-tenant Execution pools.
type pgPlanInputs struct{ pools map[string]rowQuerier }

var _ planInputsReader = pgPlanInputs{}

// planInputsSQL joins the decision to its stored plan inputs and to the admitted intent whose hash the decision names. Both joins are outer: a decision with no stored row, or one that
// names no admitted intent, still gives its own pins, with the missing members empty. The count says how many admitted versions carry the decision's hash: more than one has no one
// version to plan from, and is an error.
const planInputsSQL = `SELECT d.outcome, COALESCE(d.json ->> 'policy_version', ''), COALESCE(d.json ->> 'pack_version', ''), COALESCE(d.json ->> 'correlation_id', ''),
	COALESCE(a.intent_id, ''), COALESCE(a.version, 0), COALESCE(a.intent_hash, d.intent_hash), COALESCE(a.intent_node, ''), COALESCE(a.subject_ref, ''), COALESCE(a.logical_resolution_epoch, 0),
	p.capabilities::text, p.policy_params::text, p.facts::text, count(*) OVER ()
	FROM decision_record d
	LEFT JOIN decision_plan_inputs p ON p.tenant_id = d.tenant_id AND p.decision_id = d.decision_id
	LEFT JOIN admitted_intent a ON a.tenant_id = d.tenant_id AND a.intent_id = d.json ->> 'intent_id' AND a.intent_hash = d.intent_hash
	WHERE d.decision_id = $1 AND d.tenant_id = $2
	LIMIT 2`

// Inputs reads the pins of the grant's decision. A tenant with no pool, a context with no deadline, a decision that is not found, a decision whose hash names two admitted versions, a
// stored row that does not decode and any read failure are an error, never an empty planInputs (fail closed).
func (r pgPlanInputs) Inputs(ctx context.Context, tenantID, decisionID string) (planInputs, error) {
	if _, ok := ctx.Deadline(); !ok || tenantID == "" || decisionID == "" {
		return planInputs{}, errPlanInputsRead
	}
	pool, ok := r.pools[tenantID]
	if !ok || pool == nil {
		return planInputs{}, errPlanInputsRead
	}
	var (
		in                  planInputs
		caps, params, facts *string
		count               int64
	)
	if err := pool.QueryRow(ctx, planInputsSQL, decisionID, tenantID).Scan(&in.Outcome, &in.PolicyVersion, &in.PackVersion, &in.CorrelationID, &in.IntentID, &in.IntentVersion,
		&in.IntentHash, &in.IntentNode, &in.SubjectRef, &in.Epoch, &caps, &params, &facts, &count); err != nil || count != 1 {
		return planInputs{}, errPlanInputsRead
	}
	if caps == nil && params == nil && facts == nil {
		return in, nil
	}
	if caps == nil || params == nil || facts == nil || decodeStored(*caps, &in.Capabilities) != nil || decodeStored(*params, &in.PolicyParams) != nil || decodeStored(*facts, &in.Facts) != nil {
		return planInputs{}, errPlanInputsRead
	}
	return in, nil
}

// decodeStored decodes a stored jsonb member strictly: an unknown shape is an error.
func decodeStored(text string, into any) error {
	d := json.NewDecoder(strings.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(into); err != nil || d.More() {
		return errPlanInputsRead
	}
	return nil
}

// planInputsOver builds the reader over the Execution pools of the tenants. No pools is no reader (nil): the write path then names the gap.
func planInputsOver(pools map[string]rowQuerier) planInputsReader {
	if len(pools) == 0 {
		return nil
	}
	return pgPlanInputs{pools: pools}
}

// planInputsOverPools adapts the per-tenant Execution pools of the composition.
func planInputsOverPools(pools map[string]*pgxpool.Pool) planInputsReader {
	q := make(map[string]rowQuerier, len(pools))
	for tenant, p := range pools {
		if p != nil {
			q[tenant] = p
		}
	}
	return planInputsOver(q)
}
