package intakeadapters

// The facts of the runnable question (A363, A511, A1047; REQ-AG-001, REQ-STM-001; INV-03, INV-12, INV-14, INV-19). The preconditions of a graph read typed variables and evidence entities. The
// variables the caller learned (the continuation's own facts: case_id, the evidence packet hash) come from the question; every other variable and every entity is read by the policy's own
// FactSource, from the stored intent and the sealed snapshot. The answer is checked against the pack's declared types as the policy's facts are. A fact that cannot be read is an error, never
// a guess: the runnable port then refuses the question.

import (
	"context"
	"fmt"

	"github.com/Noemai-org/noema/services/core/internal/predicate"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/runnable"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// evidencePacketVariable is the predicate variable the question's EvidencePacket fills; the graph's conditions of the verified step read it.
const evidencePacketVariable = "evidence_packet_hash"

// Conditions gives every predicate of the intent node's action graph: node preconditions and edge conditions.
type Conditions func(ctx context.Context, tenantID, intentNode string) ([]string, error)

// RunnableFacts is the facts side of the runnable port.
type RunnableFacts struct {
	scope      predicate.Scope
	conditions Conditions
	source     FactSource
}

// NewRunnableFacts reads the pack's vocabulary and builds the reader. No pack, no conditions or no source is ErrPack.
func NewRunnableFacts(pack []byte, conditions Conditions, source FactSource) (*RunnableFacts, error) {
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
	return &RunnableFacts{scope: vocab.Scope, conditions: conditions, source: source}, nil
}

type runnableFacts struct {
	scope predicate.Scope
	env   predicate.Env
}

func (f runnableFacts) Scope() predicate.Scope { return f.scope }
func (f runnableFacts) Env() predicate.Env     { return f.env }

// FactsOf gives the facts of one runnable question.
func (r *RunnableFacts) FactsOf(ctx context.Context, q intake.RunnableQuery) (runnable.Facts, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: no runnable facts", ErrFacts)
	}
	conds, err := r.conditions(ctx, q.TenantID, q.IntentNode)
	if err != nil {
		return nil, err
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
		default:
			fromSource = append(fromSource, name)
		}
	}
	need := FactNeed{Variables: fromSource, Entities: sortedUnique(ents)}
	if len(need.Variables) > 0 || len(need.Entities) > 0 {
		got, err := r.source.PolicyFacts(ctx, intake.PolicyQuery{TenantID: q.TenantID, IntentID: q.IntentID, IntentVersion: q.IntentVersion, IntentNode: q.IntentNode, SnapshotID: q.SnapshotID}, need)
		if err != nil {
			return nil, err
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
		return nil, err
	}
	return runnableFacts{scope: r.scope, env: env}, nil
}
