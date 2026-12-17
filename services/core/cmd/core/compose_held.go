package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Noemai-org/noema/services/core/evidence/readseal"
	evidencereconciler "github.com/Noemai-org/noema/services/core/evidence/reconciler"

	"github.com/Noemai-org/noema/services/core/evidence/effectsource"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust/ownedsubject"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding"
)

// compose_held.go is what the composition adds for a node whose subject is the one the session's principal holds (GW1, A1396; REQ-TRU-002, REQ-TRU-003, REQ-AMB-003; INV-12, INV-14, INV-19;
// AGENT-09). The pack says which slot and which kind (`resolution: principal_held`); this file names neither. The enterprise's own list of what the principal holds is read through the same
// connector as the effects, with the read credential, for the session's tenant only.

// ownedSource is the connector's list of the subjects of a kind a principal holds (effectsource.Connector implements it).
type ownedSource interface {
	Owned(ctx context.Context, tenant contracts.CommonV1TenantId, kind, principal string) ([]string, error)
}

var errNoHeldSource = errors.New("cmd/core: there is no read of what a principal holds")

// heldLister is the Interpreter's list of what a principal holds.
type heldLister struct{ src ownedSource }

func (h heldLister) Held(ctx context.Context, tenantID, principalID, kind string) ([]string, error) {
	if isNilValue(h.src) {
		return nil, errNoHeldSource
	}
	return h.src.Owned(ctx, contracts.CommonV1TenantId(tenantID), kind, principalID)
}

// tenantOwnership answers T8 with the Ownership of the session's tenant. A tenant with none is refused, never answered by another's.
type tenantOwnership map[string]intake.Ownership

var _ intake.Ownership = tenantOwnership(nil)

var errNoHeldOwnershipForTenant = errors.New("cmd/core: no ownership is configured for this tenant")

func (t tenantOwnership) OwnsTarget(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (bool, error) {
	o, ok := t[tenantID]
	if !ok || isNilValue(o) {
		return false, errNoHeldOwnershipForTenant
	}
	return o.OwnsTarget(ctx, tenantID, principalID, a)
}

// heldRanker is the held list's T7: both reads, for one tenant (ownedsubject.Candidates implements it).
type heldRanker interface {
	intake.Candidates
	intake.ResolvedRanker
}

// routedCandidates asks the held list of the session's tenant first. A node it does not cover (ErrCandidatesNotNeeded) is left to the process's own Candidates, which is unchanged; any other
// error from the held list is the answer, never a reason to ask another source.
type routedCandidates struct {
	base intake.Candidates
	held map[string]heldRanker
}

var (
	_ intake.Candidates     = routedCandidates{}
	_ intake.ResolvedRanker = routedCandidates{}
)

func (r routedCandidates) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	if h, ok := r.held[tenantID]; ok && !isNilValue(h) {
		tc, err := h.ScopedCandidates(ctx, tenantID, principalID, a)
		if !errors.Is(err, intake.ErrCandidatesNotNeeded) {
			return tc, err
		}
	}
	if isNilValue(r.base) {
		return intake.TargetCandidates{}, errReadTenant
	}
	return r.base.ScopedCandidates(ctx, tenantID, principalID, a)
}

func (r routedCandidates) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	if h, ok := r.held[tenantID]; ok && !isNilValue(h) {
		tc, err := h.RankResolved(ctx, tenantID, principalID, a)
		if !errors.Is(err, intake.ErrCandidatesNotNeeded) {
			return tc, err
		}
	}
	rr, ok := r.base.(intake.ResolvedRanker)
	if !ok {
		return intake.TargetCandidates{}, intake.ErrCandidatesNotNeeded
	}
	return rr.RankResolved(ctx, tenantID, principalID, a)
}

// heldNode is the pack's data for one intent node whose subject slot is resolved from what the principal holds.
type heldNode struct {
	Slot, Kind     string
	Disambiguation intake.Disambiguation
}

// heldNodesOf reads, from the pack's bytes and its view, the nodes that have such a slot. The slot and its kind are the view's (the pack's `resolution: principal_held`); the floor is the
// pack's `understanding.ranking.absolute_floor` and the most candidates the node's `max_candidates_before_escalate`; the digit run is the platform's ceiling. A pack with no such node gives
// none and needs none of this. A held node whose floor or bound is missing or out of range is an error, never a node with a guessed value (AGENT-16).
func heldNodesOf(pack []byte, view understanding.PackView) (map[string]heldNode, error) {
	var doc struct {
		Nodes []struct {
			ID             string `json:"node_id"`
			Disambiguation struct {
				MaxCandidates int `json:"max_candidates_before_escalate"`
			} `json:"disambiguation"`
		} `json:"intent_nodes"`
		Understanding struct {
			Ranking nodeRanking `json:"ranking"`
		} `json:"understanding"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		return nil, fmt.Errorf("%w: not a pack document", errCandidateNodes)
	}
	out := map[string]heldNode{}
	for _, n := range doc.Nodes {
		node, ok := view.Node(n.ID)
		if !ok || len(node.Held) == 0 {
			continue
		}
		if len(node.Held) != 1 {
			return nil, fmt.Errorf("%w: a node has one held slot", errCandidateNodes)
		}
		floor, ok := toBasisPoints(doc.Understanding.Ranking.Floor)
		if !ok || n.Disambiguation.MaxCandidates < 1 {
			return nil, fmt.Errorf("%w: a held node needs a floor and a bound on candidates", errCandidateNodes)
		}
		for slot, kind := range node.Held {
			out[n.ID] = heldNode{Slot: slot, Kind: kind, Disambiguation: intake.Disambiguation{Floor: int64(floor), MaxCandidates: n.Disambiguation.MaxCandidates, MaxDigitRun: ceilings.MaxLabelDigitRun}}
		}
	}
	return out, nil
}

// heldAdaptersFor builds, for one tenant, the Ownership and the T7 reads of its held nodes over the enterprise's list of what a principal holds.
func heldAdaptersFor(tenant string, src ownedSource, nodes map[string]heldNode) (intake.Ownership, heldRanker, error) {
	if isNilValue(src) {
		return nil, nil, errNoHeldSource
	}
	own := make(map[string]ownedsubject.Node, len(nodes))
	cand := make(map[string]ownedsubject.CandidateNode, len(nodes))
	for id, n := range nodes {
		own[id] = ownedsubject.Node{ResourceKind: n.Kind}
		cand[id] = ownedsubject.CandidateNode{Slot: n.Slot, ResourceKind: n.Kind, Disambiguation: n.Disambiguation}
	}
	o, err := ownedsubject.New(ownedsubject.Config{TenantID: tenant, Holder: src, Nodes: own})
	if err != nil {
		return nil, nil, err
	}
	c, err := ownedsubject.NewCandidates(ownedsubject.CandidatesConfig{TenantID: tenant, Holder: src, Nodes: cand})
	if err != nil {
		return nil, nil, err
	}
	return o, c, nil
}

// heldSourceFrom is the enterprise's list of what a principal holds, from the same three settings as the effects (NOEMA_GOVERNED_*); nil when they are not all given, and then no pack's held slot
// is resolved (the Interpreter leaves the model's value out and the intent stays unresolved, so Trust asks or hands off). An invalid setting stops the process, as it does for the effects.
func heldSourceFrom(env Env) (ownedSource, error) {
	conn, _, err := effectsource.FromEnv(env.Getenv)
	if err != nil || conn == nil {
		return nil, err
	}
	return conn, nil
}

// applyHeld gives every pack of every tenant's set that has held nodes its own Ownership (T8), per tenant, in place of the one the pack's inputs could not build, and returns the held T7 reads
// of each tenant. A tenant bound to several packs gets the nodes of all of them in one adapter; a pack with none changes nothing.
func applyHeld(src ownedSource, router *packRouter, reg *packRegistry, byRef map[string]trustInputs) (map[string]heldRanker, error) {
	if isNilValue(src) || router == nil || reg == nil {
		return nil, nil
	}
	rankers := map[string]heldRanker{}
	owners := map[string]tenantOwnership{} // by pack ref
	for tenant, tr := range router.tenants {
		all := map[string]heldNode{}
		perRef := map[string]map[string]heldNode{}
		for ref := range tr.packs {
			parts, ok := reg.PartsOfSetRef(tenant, ref)
			if !ok {
				continue
			}
			nodes, err := heldNodesOf(parts.Pack, parts.View)
			if err != nil {
				return nil, err
			}
			if len(nodes) == 0 {
				continue
			}
			perRef[ref] = nodes
			for id, n := range nodes {
				all[id] = n
			}
		}
		if len(all) == 0 {
			continue
		}
		_, ranker, err := heldAdaptersFor(tenant, src, all)
		if err != nil {
			return nil, err
		}
		rankers[tenant] = ranker
		for ref, nodes := range perRef {
			own, _, err := heldAdaptersFor(tenant, src, nodes)
			if err != nil {
				return nil, err
			}
			if owners[ref] == nil {
				owners[ref] = tenantOwnership{}
			}
			owners[ref][tenant] = own
		}
	}
	for ref, o := range owners {
		in := byRef[ref]
		in.Ownership = o
		byRef[ref] = in
	}
	return rankers, nil
}

// heldClassifiers builds, for each pack that has inputs of its own, the Evidence reconciler of the held read over that pack's rule set and mapping (A1396): the sealed snapshot of a held node is
// classified by its own pack and no other. A pack whose inputs lack a part has none, and its held node is then refused by buildHeldEvidence.
func heldClassifiers(own map[string]trustInputsIn) (map[string]readseal.Reconciler, error) {
	out := map[string]readseal.Reconciler{}
	for ref, in := range own {
		if in.RuleSet == nil || in.Mapping == nil || isNilValue(in.Clock) || !in.screened() {
			continue
		}
		payloads, err := buildScreenedPayloads(in.Payloads, in.Screen)
		if err != nil {
			return nil, inputsFail("the payload reader cannot be built", err)
		}
		facts, err := evidencereconciler.New(evidencereconciler.Config{RuleSet: in.RuleSet, Mapping: in.Mapping, Payloads: payloads, Clock: in.Clock})
		if err != nil {
			return nil, inputsFail("the Reconciler's facts cannot be built", err)
		}
		out[ref] = facts
	}
	return out, nil
}
