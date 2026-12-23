package main

import (
	"context"
	"errors"
	"fmt"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_packroute_inputs.go routes the Trust inputs that read about evidence to the pack of the session's tenant that declares the intent node (GW1, A1359, A1361 slice B; REQ-TRU-016,
// REQ-TRU-003, REQ-TRU-007, REQ-CTX-003, REQ-SEC-004; INV-11, INV-12, INV-14, INV-16, INV-19; AGENT-13, AGENT-16).
//
// The four ports of compose_packroute_ports.go read a pack's capabilities, scope, authority and write rule. Ownership (T8), Evidence (T9), Reconciler (T10), Policies (T11) and Clocks read
// about a TARGET: each is built from one pack's trust profiles, rule set, evidence mapping, limits and policy book. For a tenant bound to several packs each pack gets its own instance of them
// (buildTrustInputs over that pack's own bytes), and this file picks the instance, by the intent node: the node an intent names is declared by exactly one pack of the tenant's set
// (compose_packroute.go refuses two), so the pack is never taken from the model, the utterance or the caller (INV-12, AGENT-09).
//
// Evidence and Reconciler are asked about a sealed snapshot, which names no intent; the node is the one of the intent the snapshot was sealed for, read from the tenant's own sealed snapshot
// (snapshotNodes). Fail closed: a tenant with no set, a node no pack of the set declares, a snapshot whose node cannot be read and a pack whose input is not built all refuse; no other pack's
// input answers in its place. No error names a tenant, a snapshot, a node or a ref.

// errPackInputNotBuilt is the answer for a pack of the tenant's set that has no instance of the input asked: it is a refusal, never the answer of another pack.
var errPackInputNotBuilt = errors.New("cmd/core: the pack that declares it has no such input built")

// What exactly was not built is named by one of these, each of which is also errPackInputNotBuilt, so a stopped decision says which part of the pack's decisions was missing (GW1, A1368).
var (
	errPackIntentsNotBuilt       = fmt.Errorf("%w: intents", errPackInputNotBuilt)
	errPackPlannerNotBuilt       = fmt.Errorf("%w: planner", errPackInputNotBuilt)
	errPackConfirmationsNotBuilt = fmt.Errorf("%w: confirmations", errPackInputNotBuilt)
	errPackRecorderNotBuilt      = fmt.Errorf("%w: recorder", errPackInputNotBuilt)
	errPackRunnableNotBuilt      = fmt.Errorf("%w: runnable", errPackInputNotBuilt)
	errPackOwnershipNotBuilt     = fmt.Errorf("%w: ownership", errPackInputNotBuilt)
	errPackEvidenceNotBuilt      = fmt.Errorf("%w: evidence", errPackInputNotBuilt)
	errPackReconcilerNotBuilt    = fmt.Errorf("%w: reconciler", errPackInputNotBuilt)
	errPackPoliciesNotBuilt      = fmt.Errorf("%w: policies", errPackInputNotBuilt)
	errPackClocksNotBuilt        = fmt.Errorf("%w: clocks", errPackInputNotBuilt)
)

// snapshotNodes gives the intent node of the intent a tenant's sealed snapshot was sealed for.
type snapshotNodes interface {
	NodeOfSnapshot(ctx context.Context, tenantID, snapshotID string) (string, error)
}

// sealedSnapshotNodes reads the node from the tenant's own sealed snapshot (the reader of the Evidence adapter: the tenant's login, no other).
type sealedSnapshotNodes struct{ r trustport.SnapshotReader }

func (s sealedSnapshotNodes) NodeOfSnapshot(ctx context.Context, tenantID, snapshotID string) (string, error) {
	if s.r == nil {
		return "", trustport.ErrConfig
	}
	snap, err := s.r.Sealed(ctx, tenantID, snapshotID)
	if err != nil {
		return "", err
	}
	if snap.Intent.IntentNode == "" {
		return "", trustport.ErrSnapshotIntent
	}
	return snap.Intent.IntentNode, nil
}

// routedInputs implements intake.Ownership, intake.Evidence, intake.Reconciler, intake.Policies and intake.Clocks over a pack router.
type routedInputs struct {
	router *packRouter
	nodes  snapshotNodes
	byRef  map[string]trustInputs // by the pack_ref of the tenant's set
}

var (
	_ intake.Ownership  = (*routedInputs)(nil)
	_ intake.Evidence   = (*routedInputs)(nil)
	_ intake.Reconciler = (*routedInputs)(nil)
	_ intake.Policies   = (*routedInputs)(nil)
	_ intake.Clocks     = (*routedInputs)(nil)
)

// newRoutedInputs builds the routed inputs. A missing router or node source is an error.
func newRoutedInputs(router *packRouter, nodes snapshotNodes, byRef map[string]trustInputs) (*routedInputs, error) {
	if router == nil || nodes == nil {
		return nil, trustport.ErrConfig
	}
	copied := make(map[string]trustInputs, len(byRef))
	for ref, in := range byRef {
		copied[ref] = in
	}
	return &routedInputs{router: router, nodes: nodes, byRef: copied}, nil
}

// inputsOfNode is the inputs of the pack of the tenant's set that declares the node. A tenant with no set, and a node no pack of it declares, are errPackRouteUnknown.
func (r *routedInputs) inputsOfNode(tenantID, node string) (trustInputs, error) {
	if tenantID == "" || !r.router.hasSet(tenantID) {
		return trustInputs{}, errPackRouteUnknown
	}
	rp, err := r.router.PackOfNode(tenantID, node)
	if err != nil {
		return trustInputs{}, err
	}
	in, ok := r.byRef[rp.Ref]
	if !ok {
		return trustInputs{}, errPackInputNotBuilt
	}
	return in, nil
}

func (r *routedInputs) inputsOfSnapshot(ctx context.Context, tenantID, snapshotID string) (trustInputs, error) {
	if tenantID == "" || !r.router.hasSet(tenantID) {
		return trustInputs{}, errPackRouteUnknown
	}
	node, err := r.nodes.NodeOfSnapshot(ctx, tenantID, snapshotID)
	if err != nil {
		return trustInputs{}, err
	}
	return r.inputsOfNode(tenantID, node)
}

// OwnsTarget is T8, asked of the pack that declares the intent's node.
func (r *routedInputs) OwnsTarget(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (bool, error) {
	in, err := r.inputsOfNode(tenantID, a.IntentNode)
	if err != nil {
		return false, err
	}
	if in.Ownership == nil {
		return false, errPackOwnershipNotBuilt
	}
	return in.Ownership.OwnsTarget(ctx, tenantID, principalID, a)
}

// SnapshotFreshness is T9, asked of the pack that declares the node of the intent the snapshot was sealed for.
func (r *routedInputs) SnapshotFreshness(ctx context.Context, tenantID, snapshotID string) (intake.SnapshotEvidence, error) {
	in, err := r.inputsOfSnapshot(ctx, tenantID, snapshotID)
	if err != nil {
		return intake.SnapshotEvidence{}, err
	}
	if in.Evidence == nil {
		return intake.SnapshotEvidence{}, errPackEvidenceNotBuilt
	}
	return in.Evidence.SnapshotFreshness(ctx, tenantID, snapshotID)
}

// Reconcile is T10, asked of the pack that declares the node of the intent the snapshot was sealed for: its rule set, its mapping, its original reader and its escalation reasons.
func (r *routedInputs) Reconcile(ctx context.Context, tenantID, snapshotID string) (intake.Reconciliation, error) {
	in, err := r.inputsOfSnapshot(ctx, tenantID, snapshotID)
	if err != nil {
		return intake.Reconciliation{}, err
	}
	if in.Reconciler == nil {
		return intake.Reconciliation{}, errPackReconcilerNotBuilt
	}
	return in.Reconciler.Reconcile(ctx, tenantID, snapshotID)
}

// Evaluate is T11, asked of the pack that declares the query's node.
func (r *routedInputs) Evaluate(ctx context.Context, q intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	in, err := r.inputsOfNode(q.TenantID, q.IntentNode)
	if err != nil {
		return intake.PolicyEvaluation{}, err
	}
	if in.Policies == nil {
		return intake.PolicyEvaluation{}, errPackPoliciesNotBuilt
	}
	return in.Policies.Evaluate(ctx, q)
}

// Applicable is the clocks of the pack that declares the query's node.
func (r *routedInputs) Applicable(ctx context.Context, q intake.ClockQuery) (intake.ClockSet, error) {
	in, err := r.inputsOfNode(q.TenantID, q.IntentNode)
	if err != nil {
		return intake.ClockSet{}, err
	}
	if in.Clocks == nil {
		return intake.ClockSet{}, errPackClocksNotBuilt
	}
	return in.Clocks.Applicable(ctx, q)
}

// Route is the clock routing of the pack that declares the query's node.
func (r *routedInputs) Route(ctx context.Context, q intake.ClockQuery, statuses []clocks.Status) (intake.ClockRouting, error) {
	in, err := r.inputsOfNode(q.TenantID, q.IntentNode)
	if err != nil {
		return intake.ClockRouting{}, err
	}
	if in.Clocks == nil {
		return intake.ClockRouting{}, errPackClocksNotBuilt
	}
	return in.Clocks.Route(ctx, q, statuses)
}

// packInputsIn is the builder's input for ONE pack of a tenant's set: the base (the tenants, logins, bounds, clock, injection screen and the enterprise read, which are the process's) with the
// pack's own bytes, trust pack, rule set, evidence mapping, limits files and list entities. Nothing of the process's single pack is carried over (INV-16). A pack trustpack cannot decode
// (a pack.v2) is an error: it has no trust inputs, and the router refuses what it declares.
func packInputsIn(base trustInputsIn, rp routedPack, parts packParts) (trustInputsIn, error) {
	pack, err := rp.TrustPack()
	if err != nil {
		return trustInputsIn{}, err
	}
	if parts.RuleSet == nil || parts.Mapping == nil || len(parts.Pack) == 0 {
		return trustInputsIn{}, errPackInputNotBuilt
	}
	in := base
	in.Pack = pack
	in.Verified.Pack, in.Verified.Limits, in.Verified.PriorityRouting = parts.Pack, parts.Limits, parts.PriorityRouting
	in.RuleSet, in.Mapping = parts.RuleSet, parts.Mapping
	lists, err := listEntitiesFromDescriptors(parts.Pack, parts.Mapping) // A545: from this pack's own mapping and descriptors, never the process's (they are the single pack's: gw1-run-28)
	if err != nil {
		return trustInputsIn{}, err
	}
	in.ListEntities = lists
	in.NoLists = len(lists) == 0
	return in, nil
}

// buildRoutedInputs builds the Trust inputs of every pack of every tenant's set, once per pack ref (the tenants bound to a ref share its bytes), and routes them. A pack that cannot be built is
// left out: it has no instance, and what it declares is refused (errPackInputNotBuilt), never answered by another pack. The sealed-snapshot reader that finds a snapshot's node is the tenants'
// own Trust logins.
func buildRoutedInputs(base trustInputsIn, router *packRouter, reg *packRegistry) (*routedInputs, map[string]trustInputsIn, error) {
	if router == nil || reg == nil {
		return nil, nil, trustport.ErrConfig
	}
	pools, err := base.pools()
	if err != nil {
		return nil, nil, err
	}
	snapshots, err := trustport.NewSealedSnapshots(txLogins{pools}, base.Timeout)
	if err != nil {
		return nil, nil, inputsFail("the sealed snapshot reader cannot be built", err)
	}
	byRef, ins, err := buildPerPackInputs(base, router, reg)
	if err != nil {
		return nil, nil, err
	}
	routed, err := newRoutedInputs(router, sealedSnapshotNodes{snapshots}, byRef)
	return routed, ins, err
}

// buildPerPackInputs builds the Trust inputs of every pack of every tenant's set, once per pack ref (the tenants bound to a ref share its bytes), with the inputs of the builder for each. A pack that
// cannot be built is left out: it has no instance, and what it declares is refused (errPackInputNotBuilt), never answered by another pack.
func buildPerPackInputs(base trustInputsIn, router *packRouter, reg *packRegistry) (map[string]trustInputs, map[string]trustInputsIn, error) {
	byRef := map[string]trustInputs{}
	ins := map[string]trustInputsIn{}
	for tenant, tr := range router.tenants {
		for ref, rp := range tr.packs {
			if _, done := byRef[ref]; done {
				continue
			}
			parts, ok := reg.PartsOfSetRef(tenant, ref)
			if !ok {
				continue
			}
			in, err := packInputsIn(base, rp, parts)
			if err != nil {
				continue // this pack has no Trust inputs: its nodes are refused
			}
			built, err := buildTrustInputs(in)
			if err != nil {
				return nil, nil, err // a part that is present and invalid stops the process
			}
			byRef[ref], ins[ref] = built, in
		}
	}
	return byRef, ins, nil
}
