package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"

	"github.com/jackc/pgx/v5/pgxpool"
)

// compose_planinputs.go is the pins reader of the plan source (STM-01; A868, A917, A916; REQ-STM-001, REQ-EXE-001, REQ-DATA-001; INV-03, INV-12, INV-17): the decision's pins, the admitted intent
// it names, and the inputs Trust stored with it (migration 0058), with the intent's resolved subject reference (A1008) and the decision's SLA phase (A1009), read in one statement as the tenant's own Execution login. The database binds the tenant to the login (decision_login_tenant),
// and the statement names the tenant as well. It holds no number and no default: what the database does not hold is left empty, and the plan source refuses an empty pin. A decision that is
// not found, and a stored document that is not the shape of 0058, are errors, never a planInputs.

// ErrPlanInputs is returned for a decision whose pins cannot be read; the text is fixed and carries no value.
var ErrPlanInputs = errors.New("cmd/core: the pins of the decision cannot be read")

// planInputsSQL reads the decision, the admitted intent whose hash it names (the intent's version, node and epoch are the stored row's), and the stored plan inputs. The intent and the inputs are
// outer joins: a decision without them is read with empty members, which the plan source refuses.
const planInputsSQL = `SELECT d.outcome, d.json ->> 'policy_version', d.json ->> 'pack_version', d.json ->> 'correlation_id', a.intent_id, a.intent_hash, a.version, a.intent_node,
	a.logical_resolution_epoch, a.subject_ref, p.capabilities, p.policy_params, p.facts, p.sla_phase
	FROM decision_record d
	LEFT JOIN admitted_intent a ON a.tenant_id = d.tenant_id AND a.intent_id = d.json ->> 'intent_id' AND a.intent_hash = d.json ->> 'intent_hash'
	LEFT JOIN decision_plan_inputs p ON p.tenant_id = d.tenant_id AND p.decision_id = d.decision_id
	WHERE d.tenant_id = $1 AND d.decision_id = $2`

// storePlanInputs is planInputsReader over the per-tenant Execution pools.
type storePlanInputs struct {
	pools map[string]rowQuerier
}

var _ planInputsReader = storePlanInputs{}

// Inputs reads the pins of the tenant's decision. A tenant with no pool, a context with no deadline, a decision that has no row and any read failure are an error.
func (s storePlanInputs) Inputs(ctx context.Context, tenantID, decisionID string) (planInputs, error) {
	if _, ok := ctx.Deadline(); !ok || tenantID == "" || decisionID == "" {
		return planInputs{}, ErrPlanInputs
	}
	pool, ok := s.pools[tenantID]
	if !ok || pool == nil {
		return planInputs{}, ErrPlanInputs
	}
	var (
		in                                                     planInputs
		policyVersion, packVersion, corr, intentID, hash, node *string
		subjectRef, slaPhase                                   *string
		version, epoch                                         *int32
		caps, params, facts                                    []byte
	)
	if err := pool.QueryRow(ctx, planInputsSQL, tenantID, decisionID).Scan(&in.Outcome, &policyVersion, &packVersion, &corr, &intentID, &hash, &version, &node, &epoch, &subjectRef, &caps, &params, &facts, &slaPhase); err != nil {
		return planInputs{}, ErrPlanInputs
	}
	in.PolicyVersion, in.PackVersion, in.CorrelationID = deref(policyVersion), deref(packVersion), deref(corr)
	in.IntentID, in.IntentHash, in.IntentNode = deref(intentID), deref(hash), deref(node)
	in.SubjectRef, in.SLAPhase = deref(subjectRef), deref(slaPhase)
	if version != nil {
		in.IntentVersion = int(*version)
	}
	if epoch != nil {
		e := int64(*epoch)
		in.LogicalResolutionEpoch = &e
	}
	in.PolicyID = policyIDOf(in.PolicyVersion)
	var err error
	if in.Capabilities, in.PolicyParams, in.Facts, err = storedInputs(caps, params, facts); err != nil {
		return planInputs{}, ErrPlanInputs
	}
	return in, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var policyVersionRe = regexp.MustCompile(`\A([a-z][a-z0-9_]*(?:\.[a-z][a-z0-9_]*)*)@[0-9]+\.[0-9]+(?:\.[0-9]+)?\z`)

// policyIDOf is the id of a pinned policy version of the form id@version (decision-record.v3), and empty for any other text: the key's policy scope is the policy's id, never its version (A916).
func policyIDOf(version string) string {
	m := policyVersionRe.FindStringSubmatch(version)
	if m == nil {
		return ""
	}
	return m[1]
}

// storedInputs decodes the three jsonb members of migration 0058. A member that is NULL (no row stored) is nil; a member that is not the shape the migration's CHECK enforces is an error.
func storedInputs(caps, params, facts []byte) ([]string, map[string]map[string]string, map[string]string, error) {
	var c []string
	var p map[string]map[string]string
	var f map[string]string
	if caps != nil {
		if err := json.Unmarshal(caps, &c); err != nil {
			return nil, nil, nil, fmt.Errorf("capabilities: %w", err)
		}
	}
	if params != nil {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, nil, nil, fmt.Errorf("policy params: %w", err)
		}
	}
	if facts != nil {
		if err := json.Unmarshal(facts, &f); err != nil {
			return nil, nil, nil, fmt.Errorf("facts: %w", err)
		}
	}
	return c, p, f, nil
}

// planInputsOver builds the reader over the Execution pools of the tenants. No pool is no reader (nil): the write path then names the gap.
func planInputsOver(pools map[string]*pgxpool.Pool) planInputsReader {
	qs := make(map[string]rowQuerier, len(pools))
	for tenant, p := range pools {
		if p != nil {
			qs[tenant] = p
		}
	}
	if len(qs) == 0 {
		return nil
	}
	return storePlanInputs{pools: qs}
}
