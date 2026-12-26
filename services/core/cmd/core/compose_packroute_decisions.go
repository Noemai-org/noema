package main

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// compose_packroute_decisions.go routes the decision adapters (Intents, Planner, Confirmations, Recorder) to the pack of the session's tenant that declares the intent node (GW1, A1359,
// A1361 slice B; REQ-TRU-003, REQ-TRU-008, REQ-TRU-016, REQ-SEC-004; INV-11, INV-12, INV-14, INV-16; AGENT-13, AGENT-16).
//
// Each is built from ONE pack: the stored intent is decoded by the pack's nodes and identity, the plan by its graphs, the confirmation by its policy and the Record by its escalation graph,
// policy and slot families. For a tenant bound to several packs each pack gets its own instance (buildDecisions over that pack), and the instance is picked here by the intent's node. An intent
// stored under a pack is read only by that pack's Intents (it refuses another pack's: "admitted under another pack or version"). The node of a stored intent is read from the tenant's own
// Trust login (intentNodes), never from the request. A tenant with no set, an intent that is not the tenant's, a node no pack declares and a pack with no instance all refuse.

// intentNodes gives the intent node of a tenant's stored intent.
type intentNodes interface {
	NodeOfIntent(ctx context.Context, tenantID, intentID string, version int) (string, error)
}

// poolIntentNodes reads the node from admitted_intent with the tenant's own Trust login: no other tenant's login, and no row of another tenant (the query names the tenant).
type poolIntentNodes struct{ pools map[string]*pgxpool.Pool }

var errNoIntentNode = errors.New("cmd/core: the stored intent has no readable node")

func (p poolIntentNodes) NodeOfIntent(ctx context.Context, tenantID, intentID string, version int) (string, error) {
	pool, ok := p.pools[tenantID]
	if !ok || pool == nil || tenantID == "" || intentID == "" || version < 1 {
		return "", errNoIntentNode
	}
	var node string
	err := pool.QueryRow(ctx, `SELECT intent_node FROM admitted_intent WHERE tenant_id = $1 AND intent_id = $2 AND version = $3`, tenantID, intentID, version).Scan(&node)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", intake.ErrNotFound
	}
	if err != nil || node == "" {
		return "", errNoIntentNode
	}
	return node, nil
}

// routedDecisions implements intake.Intents, intake.Planner, intake.Confirmations and intake.Recorder over a pack router.
type routedDecisions struct {
	router *packRouter
	nodes  intentNodes
	byRef  map[string]decisionParts
}

var (
	_ intake.Intents       = (*routedDecisions)(nil)
	_ intake.Planner       = (*routedDecisions)(nil)
	_ intake.Confirmations = (*routedDecisions)(nil)
	_ intake.Recorder      = (*routedDecisions)(nil)
)

// newRoutedDecisions builds the routed decisions. A missing router or node source is an error.
func newRoutedDecisions(router *packRouter, nodes intentNodes, byRef map[string]decisionParts) (*routedDecisions, error) {
	if router == nil || nodes == nil {
		return nil, trustport.ErrConfig
	}
	copied := make(map[string]decisionParts, len(byRef))
	for ref, d := range byRef {
		copied[ref] = d
	}
	return &routedDecisions{router: router, nodes: nodes, byRef: copied}, nil
}

func (r *routedDecisions) ofNode(tenantID, node string) (decisionParts, error) {
	if tenantID == "" || !r.router.hasSet(tenantID) {
		return decisionParts{}, errPackRouteUnknown
	}
	rp, err := r.router.PackOfNode(tenantID, node)
	if err != nil {
		return decisionParts{}, err
	}
	d, ok := r.byRef[rp.Ref]
	if !ok {
		return decisionParts{}, errPackInputNotBuilt
	}
	return d, nil
}

func (r *routedDecisions) ofIntent(ctx context.Context, tenantID, intentID string, version int) (decisionParts, error) {
	if tenantID == "" || !r.router.hasSet(tenantID) {
		return decisionParts{}, errPackRouteUnknown
	}
	node, err := r.nodes.NodeOfIntent(ctx, tenantID, intentID, version)
	if err != nil {
		return decisionParts{}, err
	}
	return r.ofNode(tenantID, node)
}

// Get reads the stored intent with the Intents adapter of the pack that declares the node the tenant's stored intent names.
func (r *routedDecisions) Get(ctx context.Context, tenantID, intentID string, version int) (intake.AdmittedIntent, error) {
	d, err := r.ofIntent(ctx, tenantID, intentID, version)
	if err != nil {
		return intake.AdmittedIntent{}, err
	}
	if d.Intents == nil {
		return intake.AdmittedIntent{}, errPackIntentsNotBuilt
	}
	return d.Intents.Get(ctx, tenantID, intentID, version)
}

// LatestVersion is the newest stored version of the tenant's intent. The question is the same whichever pack asks it (one query of the tenant's own rows by intent id), so the first built pack, in
// the order of the refs, answers; a tenant with no set is refused.
func (r *routedDecisions) LatestVersion(ctx context.Context, tenantID, intentID string) (int, error) {
	if tenantID == "" || !r.router.hasSet(tenantID) {
		return 0, errPackRouteUnknown
	}
	refs := make([]string, 0, len(r.byRef))
	for ref, d := range r.byRef {
		if _, bound := r.router.tenants[tenantID].packs[ref]; bound && d.Intents != nil {
			refs = append(refs, ref)
		}
	}
	slices.Sort(refs)
	if len(refs) == 0 {
		return 0, errPackIntentsNotBuilt
	}
	return r.byRef[refs[0]].Intents.LatestVersion(ctx, tenantID, intentID)
}

// Verify repeats the gate's checks with the Intents adapter of the pack that declares the intent's node.
func (r *routedDecisions) Verify(ctx context.Context, a intake.AdmittedIntent) error {
	d, err := r.ofNode(a.TenantID, a.IntentNode)
	if err != nil {
		return err
	}
	if d.Intents == nil {
		return errPackIntentsNotBuilt
	}
	return d.Intents.Verify(ctx, a)
}

// Plan is T14's planner of the pack that declares the request's node.
func (r *routedDecisions) Plan(ctx context.Context, req intake.PlanRequest) (intake.Plan, error) {
	d, err := r.ofNode(req.TenantID, req.IntentNode)
	if err != nil {
		return intake.Plan{}, err
	}
	if d.Planner == nil {
		return intake.Plan{}, errPackPlannerNotBuilt
	}
	return d.Planner.Plan(ctx, req)
}

// Status is the confirmation status under the policy of the pack that declares the intent's node.
func (r *routedDecisions) Status(ctx context.Context, a intake.AdmittedIntent, f intake.FreshBinding) (intake.Confirmation, error) {
	d, err := r.ofNode(a.TenantID, a.IntentNode)
	if err != nil {
		return intake.Confirmation{}, err
	}
	if d.Confirmations == nil {
		return intake.Confirmation{}, errPackConfirmationsNotBuilt
	}
	return d.Confirmations.Status(ctx, a, f)
}

// LateAccept asks the Confirmations of the pack that declares the intent's node (US-18, INV-25). A pack whose port cannot say is an error, never "nobody accepted".
func (r *routedDecisions) LateAccept(ctx context.Context, a intake.AdmittedIntent, evidenceHash string) (intake.Confirmation, bool, error) {
	d, err := r.ofNode(a.TenantID, a.IntentNode)
	if err != nil {
		return intake.Confirmation{}, false, err
	}
	p, ok := d.Confirmations.(interface {
		LateAccept(context.Context, intake.AdmittedIntent, string) (intake.Confirmation, bool, error)
	})
	if !ok {
		return intake.Confirmation{}, false, errPackConfirmationsNotBuilt
	}
	return p.LateAccept(ctx, a, evidenceHash)
}

// Record writes the decision with the Recorder of the pack that declares the node of the intent the decision is on.
func (r *routedDecisions) Record(ctx context.Context, req intake.RecordRequest) (intake.RecordResult, error) {
	d, err := r.ofIntent(ctx, req.TenantID, req.IntentID, req.IntentVersion)
	if err != nil {
		return intake.RecordResult{}, err
	}
	if d.Recorder == nil {
		return intake.RecordResult{}, errPackRecorderNotBuilt
	}
	return d.Recorder.Record(ctx, req)
}

// packDecisionsIn is what the decisions of one pack of a tenant's set are built from: the wiring's inputs with the pack's own trust pack and verified bytes (INV-16), and the pack's own Trust inputs.
type packDecisionsIn struct {
	In       trustWiringIn
	Base     trustInputsIn // the process's shared Trust inputs (logins, bounds, screen); each pack's own are in Inputs
	Inputs   map[string]trustInputs
	Own      map[string]trustInputsIn
	Routed   *routedTrust
	PlanText int // NOEMA_PLAN_TEXT_MAX_BYTES, zero when not given
}

// buildRoutedDecisions builds the decisions of every pack that has Trust inputs and routes them by the node of the stored intent. A pack whose decisions cannot be built has no instance: what it
// declares is refused (errPackInputNotBuilt), never answered by another pack, and the legacy single pack is not consulted.
func buildRoutedDecisions(in packDecisionsIn, router *packRouter) (*routedDecisions, error) {
	if router == nil {
		return nil, trustport.ErrConfig
	}
	byRef := map[string]decisionParts{}
	for _, tr := range router.tenants {
		for ref, rp := range tr.packs {
			own, ok := in.Own[ref]
			if _, done := byRef[ref]; done || !ok || rp.Pack == nil {
				continue
			}
			pin, di, err := decisionInputsOfPack(in, rp, own, router)
			if err != nil {
				continue
			}
			if isNilValue(pin.Begin) && isNilValue(pin.Facts) { // as the single pack's: the seams are built here from the Record reads, over this pack's own inputs
				b, f, _, _, ferr := buildRecordFacts(pin, own, in.Inputs[ref], in.Routed)
				if ferr != nil {
					continue
				}
				if b != nil && f != nil {
					di.Begin, di.Facts = b, f
				}
			}
			parts, err := buildDecisions(di)
			if err != nil {
				continue
			}
			byRef[ref] = parts
		}
	}
	return newRoutedDecisions(router, poolIntentNodes{pools: in.In.Pools}, byRef)
}

// decisionInputsOfPack is what the decisions of one pack of a tenant's set are built from: the wiring's inputs with that pack's own trust pack and verified bytes.
func decisionInputsOfPack(in packDecisionsIn, rp routedPack, own trustInputsIn, router *packRouter) (trustWiringIn, decisionInputs, error) {
	pin := in.In
	pin.Pack = rp.Pack
	pin.Verified.Pack, pin.Verified.Limits = own.Verified.Pack, own.Verified.Limits
	di, err := decisionInputsFrom(pin)
	if err != nil {
		return trustWiringIn{}, decisionInputs{}, err
	}
	di.OwnEscalationOnly = true
	di.PlanTextMaxBytes = in.PlanText
	di.TenantPacks = router.trustPacks()
	return pin, di, nil
}

// ServesPolicyConfirm says a policy CONFIRM is recorded at T13 with its request (A1565). T11 does not know the pack, so it is true only when there is a pack and every pack's own Confirmations says so.
func (r *routedDecisions) ServesPolicyConfirm() bool {
	if len(r.byRef) == 0 {
		return false
	}
	for _, d := range r.byRef {
		s, ok := d.Confirmations.(interface{ ServesPolicyConfirm() bool })
		if !ok || !s.ServesPolicyConfirm() {
			return false
		}
	}
	return true
}
