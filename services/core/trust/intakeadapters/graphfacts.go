package intakeadapters

// The facts of the runnable question (A363, A511, A1047; REQ-AG-001, REQ-STM-001; INV-03, INV-12, INV-14, INV-19). The preconditions of a graph read typed variables and evidence entities. The
// variables the caller learned (the continuation's own facts: case_id, the evidence packet hash) come from the question; every other variable and every entity is read by the policy's own
// FactSource, from the stored intent and the sealed snapshot. The answer is checked against the pack's declared types as the policy's facts are. A fact that cannot be read is an error, never
// a guess: the runnable port then refuses the question.

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// evidencePacketVariable is the predicate variable the question's EvidencePacket fills; the graph's conditions of the verified step read it.
const evidencePacketVariable = "evidence_packet_hash"

// caseVariable is the predicate variable the continuation learns: the id of the record an earlier step created. A first evaluation has none, so it is null there (never asked of the source).
const caseVariable = "case_id"

// Conditions gives every predicate of the intent node's action graph: node preconditions and edge conditions.
type Conditions func(ctx context.Context, tenantID, intentNode string) ([]string, error)

// GraphFacts reads the facts of a runnable question. It is the Trust side of the runnable port: it names no orchestrator type, and the orchestrator's adapter (runnableport.FactsAdapter)
// wraps its answer (A1081).
type GraphFacts struct {
	scope      predicate.Scope
	conditions Conditions
	step       StepConditions
	source     FactSource
}

// StepConditions gives the predicates of one step of the intent node's graph: its own node's preconditions and the conditions of the edges into that node (A1258).
type StepConditions func(ctx context.Context, tenantID, intentNode, capabilityID string) ([]string, error)

// WithStepConditions returns the reader with the step conditions set: a question that names a capability (a continuation) then reads only the facts of that step.
func (r *GraphFacts) WithStepConditions(f StepConditions) *GraphFacts {
	c := *r
	c.step = f
	return &c
}

// NewGraphFacts reads the pack's vocabulary and builds the reader. No pack, no conditions or no source is ErrPack.
func NewGraphFacts(pack []byte, conditions Conditions, source FactSource) (*GraphFacts, error) {
	if conditions == nil || source == nil {
		return nil, fmt.Errorf("%w: the runnable facts need the graph's conditions and a fact source", ErrPack)
	}
	top, err := topLevel(pack, "capabilities", "predicate_variables", "evidence_descriptors")
	if err != nil {
		return nil, err
	}
	vocab, err := vocabulary(top)
	if err != nil {
		return nil, err
	}
	return &GraphFacts{scope: vocab.Scope, conditions: conditions, source: source}, nil
}

// Read gives the vocabulary scope and the checked environment of one runnable question.
func (r *GraphFacts) Read(ctx context.Context, q intake.RunnableQuery) (predicate.Scope, predicate.Env, error) {
	if r == nil {
		return predicate.Scope{}, predicate.Env{}, fmt.Errorf("%w: no runnable facts", ErrFacts)
	}
	var conds []string
	var err error
	if q.CapabilityID != "" && r.step != nil {
		conds, err = r.step(ctx, q.TenantID, q.IntentNode, q.CapabilityID)
	} else {
		conds, err = r.conditions(ctx, q.TenantID, q.IntentNode)
	}
	if err != nil {
		return predicate.Scope{}, predicate.Env{}, err
	}
	var vars, ents []string
	for _, c := range conds {
		v, e := reads(c, r.scope)
		vars, ents = append(vars, v...), append(ents, e...)
	}
	given := FactSet{Variables: map[string]predicate.Value{}, Entities: map[string][]predicate.Row{}}
	var fromSource []string
	for _, name := range sortedUnique(vars) {
		switch {
		case name == evidencePacketVariable:
			given.Variables[name] = predicate.Value{} // null unless the question carries a packet
			if q.EvidencePacket != "" {
				given.Variables[name] = predicate.Value{Kind: r.scope.Variables[name].Kind, S: q.EvidencePacket}
			}
		case q.Facts != nil && q.Facts[name] != "":
			given.Variables[name] = predicate.Value{Kind: r.scope.Variables[name].Kind, S: q.Facts[name]} // a reference or a string: the declared kind holds the text
		case name == caseVariable:
			given.Variables[name] = predicate.Value{} // no case yet: null, so a step that needs one is not runnable
		default:
			fromSource = append(fromSource, name)
		}
	}
	need := FactNeed{Variables: fromSource, Entities: sortedUnique(ents)}
	if len(need.Variables) > 0 || len(need.Entities) > 0 {
		got, err := r.source.PolicyFacts(ctx, intake.PolicyQuery{TenantID: q.TenantID, IntentID: q.IntentID, IntentVersion: q.IntentVersion, IntentNode: q.IntentNode, SnapshotID: q.SnapshotID}, need)
		if err != nil {
			return predicate.Scope{}, predicate.Env{}, err
		}
		for k, v := range got.Variables {
			given.Variables[k] = v
		}
		for k, v := range got.Entities {
			given.Entities[k] = v
		}
	}
	all := FactNeed{Variables: sortedUnique(vars), Entities: sortedUnique(ents)}
	env, err := checkFacts(given, all, r.scope)
	if err != nil {
		return predicate.Scope{}, predicate.Env{}, err
	}
	return r.scope, env, nil
}
