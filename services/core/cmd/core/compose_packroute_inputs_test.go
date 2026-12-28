package main

// GW1, A1359 and A1361 slice B (REQ-TRU-016, REQ-TRU-003, REQ-TRU-007, REQ-CTX-003, REQ-SEC-004; INV-11, INV-12, INV-14, INV-16, INV-19; AGENT-13): the Trust inputs that read about evidence
// (Ownership T8, Evidence T9, Reconciler T10, Policies T11, Clocks) are routed to the pack of the SESSION's tenant that declares the intent node, as the four pack-reading ports already are.
// A snapshot is routed by the node of the intent it was sealed for, read from the tenant's own sealed snapshot (never from the caller). A node no pack of the tenant's set declares, a tenant with
// no set, a snapshot whose node cannot be read and a pack whose inputs are not built all refuse; nothing is answered by another pack. The two packs are the REAL packs on main, found
// through the shared fixture (INV-14: this file spells no pack's name). No database; every tenant, snapshot and answer is SYNTHETIC.

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// tagged is one pack's answer: every input of the fake pack returns its own tag, so a wrong route is visible in the answer.
type tagged struct{ tag string }

func (g tagged) OwnsTarget(context.Context, string, string, intake.AdmittedIntent) (bool, error) {
	return g.tag == "owner", nil
}
func (g tagged) SnapshotFreshness(context.Context, string, string) (intake.SnapshotEvidence, error) {
	return intake.SnapshotEvidence{IntentID: g.tag}, nil
}
func (g tagged) Reconcile(context.Context, string, string) (intake.Reconciliation, error) {
	return intake.Reconciliation{Source: g.tag}, nil
}
func (g tagged) Evaluate(context.Context, intake.PolicyQuery) (intake.PolicyEvaluation, error) {
	return intake.PolicyEvaluation{ReasonCode: g.tag}, nil
}
func (g tagged) Applicable(context.Context, intake.ClockQuery) (intake.ClockSet, error) {
	return intake.ClockSet{AtRisk: clocks.Ratio{}}, nil
}
func (g tagged) Route(_ context.Context, _ intake.ClockQuery, _ []clocks.Status) (intake.ClockRouting, error) {
	return intake.ClockRouting{ReasonCode: g.tag}, nil
}

// fixedNodes answers the node a snapshot was sealed for.
type fixedNodes map[string]string

func (f fixedNodes) NodeOfSnapshot(_ context.Context, tenant, snapshotID string) (string, error) {
	if n, ok := f[tenant+"/"+snapshotID]; ok {
		return n, nil
	}
	return "", errors.New("no such snapshot")
}

type twoPackWorld struct {
	router       *packRouter
	firstRef     string // the set refs of the two real packs
	secondRef    string
	firstNode    string // an intent node each declares, as its file declares it
	secondNode   string
	first        tagged
	second       tagged
	snapshotOf   fixedNodes
	routed       *routedInputs
	tenant, lone string
}

func nodeOfRef(t *testing.T, r *packRouter, tenant, ref string) string {
	t.Helper()
	var nodes []string
	for n, owner := range r.tenants[tenant].nodes {
		if owner == ref {
			nodes = append(nodes, n)
		}
	}
	if len(nodes) == 0 {
		t.Fatalf("the pack %q declares no intent node", ref)
	}
	slices.Sort(nodes)
	return nodes[0]
}

func newTwoPackWorld(t *testing.T) twoPackWorld {
	t.Helper()
	sets := map[string]packset.Set{"ten_aa": realSet(t)}
	router, err := newPackRouter(sets)
	if err != nil {
		t.Fatal(err)
	}
	w := twoPackWorld{router: router, firstRef: realPacks[0].ref, secondRef: realPacks[1].ref, tenant: "ten_aa", lone: "ten_zz"}
	w.firstNode, w.secondNode = nodeOfRef(t, router, w.tenant, w.firstRef), nodeOfRef(t, router, w.tenant, w.secondRef)
	w.first, w.second = tagged{tag: "first"}, tagged{tag: "second"}
	w.snapshotOf = fixedNodes{w.tenant + "/evs_first": w.firstNode, w.tenant + "/evs_second": w.secondNode, w.lone + "/evs_x": w.firstNode}
	byRef := map[string]trustInputs{
		w.firstRef:  {Ownership: w.first, Evidence: w.first, Reconciler: w.first, Policies: w.first, Clocks: w.first},
		w.secondRef: {Ownership: w.second, Evidence: w.second, Reconciler: w.second, Policies: w.second, Clocks: w.second},
	}
	w.routed, err = newRoutedInputs(router, w.snapshotOf, byRef)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestEvidenceAndReconcilerAreRoutedByTheNodeTheSnapshotWasSealedFor(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	ctx := context.Background()
	for snap, want := range map[string]string{"evs_first": "first", "evs_second": "second"} {
		ev, err := w.routed.SnapshotFreshness(ctx, w.tenant, snap)
		if err != nil || ev.IntentID != want {
			t.Errorf("evidence of %s: %q, %v; want the %s pack's", snap, ev.IntentID, err, want)
		}
		rec, err := w.routed.Reconcile(ctx, w.tenant, snap)
		if err != nil || rec.Source != want {
			t.Errorf("reconciliation of %s: %q, %v; want the %s pack's", snap, rec.Source, err, want)
		}
	}
}

func TestPoliciesAndClocksAreRoutedByTheIntentNodeOfTheQuery(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	ctx := context.Background()
	for node, want := range map[string]string{w.firstNode: "first", w.secondNode: "second"} {
		pe, err := w.routed.Evaluate(ctx, intake.PolicyQuery{TenantID: w.tenant, IntentNode: node})
		if err != nil || pe.ReasonCode != want {
			t.Errorf("policy for %s: %q, %v; want the %s pack's", node, pe.ReasonCode, err, want)
		}
		cr, err := w.routed.Route(ctx, intake.ClockQuery{TenantID: w.tenant, IntentNode: node}, nil)
		if err != nil || cr.ReasonCode != want {
			t.Errorf("clock route for %s: %q, %v; want the %s pack's", node, cr.ReasonCode, err, want)
		}
		if _, err := w.routed.Applicable(ctx, intake.ClockQuery{TenantID: w.tenant, IntentNode: node}); err != nil {
			t.Errorf("clocks applicable for %s: %v", node, err)
		}
	}
}

func TestOwnershipIsAskedOfThePackThatDeclaresTheIntentsNode(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	ctx := context.Background()
	got, err := w.routed.OwnsTarget(ctx, w.tenant, "usr_1", intake.AdmittedIntent{TenantID: w.tenant, IntentNode: w.firstNode})
	if err != nil || got {
		t.Errorf("first pack's ownership: %v, %v", got, err)
	}
	if _, err := w.routed.OwnsTarget(ctx, w.tenant, "usr_1", intake.AdmittedIntent{TenantID: w.tenant, IntentNode: "no.such.node"}); !errors.Is(err, errPackRouteUnknown) {
		t.Errorf("a node no pack declares: %v; want errPackRouteUnknown, never owned and never not owned", err)
	}
}

func TestAnInputIsRefusedForANodeNoPackDeclaresATenantWithNoSetAndASnapshotWithNoNode(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	ctx := context.Background()
	cases := map[string]func() error{
		"policy, unknown node": func() error {
			_, e := w.routed.Evaluate(ctx, intake.PolicyQuery{TenantID: w.tenant, IntentNode: "no.such.node"})
			return e
		},
		"policy, no tenant set": func() error {
			_, e := w.routed.Evaluate(ctx, intake.PolicyQuery{TenantID: w.lone, IntentNode: w.firstNode})
			return e
		},
		"clocks, unknown node": func() error {
			_, e := w.routed.Applicable(ctx, intake.ClockQuery{TenantID: w.tenant, IntentNode: "no.such.node"})
			return e
		},
		"evidence, no tenant set": func() error { _, e := w.routed.SnapshotFreshness(ctx, w.lone, "evs_x"); return e },
		"evidence, no node":       func() error { _, e := w.routed.SnapshotFreshness(ctx, w.tenant, "evs_nowhere"); return e },
		"reconcile, no node":      func() error { _, e := w.routed.Reconcile(ctx, w.tenant, "evs_nowhere"); return e },
	}
	for name, call := range cases {
		if err := call(); err == nil {
			t.Errorf("%s: answered; want a refusal", name)
		}
	}
}

func TestAPackWhoseInputIsNotBuiltRefusesAndNoOtherPackAnswersForIt(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	byRef := map[string]trustInputs{w.firstRef: {Evidence: w.first, Reconciler: w.first, Policies: w.first, Clocks: w.first, Ownership: w.first}, w.secondRef: {Evidence: w.second}}
	r, err := newRoutedInputs(w.router, w.snapshotOf, byRef)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := r.Reconcile(ctx, w.tenant, "evs_second"); !errors.Is(err, errPackInputNotBuilt) {
		t.Errorf("a pack with no Reconciler: %v; want errPackInputNotBuilt", err)
	}
	if _, err := r.Evaluate(ctx, intake.PolicyQuery{TenantID: w.tenant, IntentNode: w.secondNode}); !errors.Is(err, errPackInputNotBuilt) {
		t.Errorf("a pack with no Policies: %v; want errPackInputNotBuilt", err)
	}
}

func TestARoutedInputsNeedsARouterANodeSourceAndEveryPackOfTheSets(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	if _, err := newRoutedInputs(nil, w.snapshotOf, nil); err == nil {
		t.Error("no router: built")
	}
	if _, err := newRoutedInputs(w.router, nil, nil); err == nil {
		t.Error("no node source: built")
	}
}

// packInputsFixture binds the two real packs to one tenant and returns what the builder needs: the router, the registry of the Understanding half (bound) and the base inputs.
func packInputsFixture(t *testing.T) (*packRouter, *packRegistry, packset.Set) {
	t.Helper()
	set := realSet(t)
	router, err := newPackRouter(map[string]packset.Set{"ten_aa": set})
	if err != nil {
		t.Fatal(err)
	}
	reg := newPackRegistry(packParts{})
	err = reg.bind(map[string]packset.Set{"ten_aa": set}, testPackLimits, nil, func(_ string, p packParts) (tenantPack, error) { return tenantPack{Parts: p}, nil })
	if err != nil {
		t.Fatal(err)
	}
	return router, reg, set
}

func TestEachPacksInputsAreBuiltFromItsOwnBytesRuleSetMappingLimitsAndLists(t *testing.T) {
	t.Parallel()
	router, reg, _ := packInputsFixture(t)
	base := trustInputsIn{Tenants: []string{"ten_aa"}}
	got := map[string]trustInputsIn{}
	for _, ref := range []string{realPacks[0].ref, realPacks[1].ref} {
		parts, ok := reg.PartsOfSetRef("ten_aa", ref)
		if !ok {
			t.Fatalf("the registry has no parts for %q", ref)
		}
		rp, ok := router.tenants["ten_aa"].packs[ref]
		if !ok {
			t.Fatalf("the router has no pack %q", ref)
		}
		in, err := packInputsIn(base, rp, parts)
		if err != nil {
			t.Fatalf("%s: %v", ref, err)
		}
		got[ref] = in
	}
	a, b := got[realPacks[0].ref], got[realPacks[1].ref]
	if a.RuleSet == b.RuleSet || a.Mapping == b.Mapping || string(a.Verified.Pack) == string(b.Verified.Pack) || a.Pack == b.Pack {
		t.Fatal("two packs share a rule set, a mapping, a pack file or a trust pack")
	}
	if len(b.Verified.Limits) == 0 {
		t.Error("the second pack's own limits files are not carried")
	}
	for ref, in := range got {
		if in.Pack == nil || in.RuleSet == nil || in.Mapping == nil || len(in.Verified.Pack) == 0 || len(in.Tenants) != 1 {
			t.Errorf("%s: an input of the pack is missing", ref)
		}
	}
	if _, ok := reg.PartsOfSetRef("ten_bb", realPacks[0].ref); ok {
		t.Error("a tenant with no set has parts")
	}
}

// taggedDecisions is one pack's decision adapters: every answer carries the pack's tag.
type taggedDecisions struct{ tag string }

func (d taggedDecisions) Get(_ context.Context, tenantID, _ string, _ int) (intake.AdmittedIntent, error) {
	return intake.AdmittedIntent{TenantID: tenantID, IntentNode: d.tag}, nil
}
func (d taggedDecisions) LatestVersion(context.Context, string, string) (int, error) { return 7, nil }
func (d taggedDecisions) Verify(context.Context, intake.AdmittedIntent) error        { return nil }
func (d taggedDecisions) Plan(context.Context, intake.PlanRequest) (intake.Plan, error) {
	return intake.Plan{Hash: d.tag}, nil
}
func (d taggedDecisions) Status(context.Context, intake.AdmittedIntent, intake.FreshBinding) (intake.Confirmation, error) {
	return intake.Confirmation{RequestID: d.tag}, nil
}
func (d taggedDecisions) Record(context.Context, intake.RecordRequest) (intake.RecordResult, error) {
	return intake.RecordResult{DecisionID: d.tag}, nil
}

// fixedIntentNodes answers the node of a stored intent.
type fixedIntentNodes map[string]string

func (f fixedIntentNodes) NodeOfIntent(_ context.Context, tenant, intentID string, version int) (string, error) {
	if n, ok := f[tenant+"/"+intentID]; ok {
		return n, nil
	}
	return "", errors.New("no such intent")
}

func TestDecisionsAreRoutedByTheNodeOfTheIntentAndRefuseWhenNoPackAnswers(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	byRef := map[string]decisionParts{
		w.firstRef:  {Intents: taggedDecisions{"first"}, Planner: taggedDecisions{"first"}, Confirmations: taggedDecisions{"first"}, Recorder: taggedDecisions{"first"}},
		w.secondRef: {Intents: taggedDecisions{"second"}, Planner: taggedDecisions{"second"}, Confirmations: taggedDecisions{"second"}, Recorder: taggedDecisions{"second"}},
	}
	nodes := fixedIntentNodes{w.tenant + "/int_first": w.firstNode, w.tenant + "/int_second": w.secondNode}
	d, err := newRoutedDecisions(w.router, nodes, byRef)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for id, want := range map[string]string{"int_first": "first", "int_second": "second"} {
		got, err := d.Get(ctx, w.tenant, id, 1)
		if err != nil || got.IntentNode != want {
			t.Errorf("Get(%s): %q, %v; want the %s pack's", id, got.IntentNode, err, want)
		}
		rec, err := d.Record(ctx, intake.RecordRequest{TenantID: w.tenant, IntentID: id, IntentVersion: 1})
		if err != nil || rec.DecisionID != want {
			t.Errorf("Record(%s): %q, %v; want the %s pack's", id, rec.DecisionID, err, want)
		}
	}
	for node, want := range map[string]string{w.firstNode: "first", w.secondNode: "second"} {
		if p, err := d.Plan(ctx, intake.PlanRequest{TenantID: w.tenant, IntentNode: node}); err != nil || p.Hash != want {
			t.Errorf("Plan(%s): %q, %v", node, p.Hash, err)
		}
		if c, err := d.Status(ctx, intake.AdmittedIntent{TenantID: w.tenant, IntentNode: node}, intake.FreshBinding{}); err != nil || c.RequestID != want {
			t.Errorf("Status(%s): %q, %v", node, c.RequestID, err)
		}
		if err := d.Verify(ctx, intake.AdmittedIntent{TenantID: w.tenant, IntentNode: node}); err != nil {
			t.Errorf("Verify(%s): %v", node, err)
		}
	}
	refused := map[string]func() error{
		"get, unknown intent":     func() error { _, e := d.Get(ctx, w.tenant, "int_nowhere", 1); return e },
		"get, tenant with no set": func() error { _, e := d.Get(ctx, w.lone, "int_first", 1); return e },
		"record, no intent":       func() error { _, e := d.Record(ctx, intake.RecordRequest{TenantID: w.tenant}); return e },
		"plan, unknown node": func() error {
			_, e := d.Plan(ctx, intake.PlanRequest{TenantID: w.tenant, IntentNode: "no.such.node"})
			return e
		},
		"status, unknown node": func() error {
			_, e := d.Status(ctx, intake.AdmittedIntent{TenantID: w.tenant, IntentNode: "no.such.node"}, intake.FreshBinding{})
			return e
		},
	}
	for name, call := range refused {
		if err := call(); err == nil {
			t.Errorf("%s: answered; want a refusal", name)
		}
	}
	if v, err := d.LatestVersion(ctx, w.tenant, "int_first"); err != nil || v != 7 {
		t.Errorf("LatestVersion: %d, %v", v, err)
	}
	only := map[string]decisionParts{w.firstRef: byRef[w.firstRef]}
	d2, err := newRoutedDecisions(w.router, nodes, only)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d2.Plan(ctx, intake.PlanRequest{TenantID: w.tenant, IntentNode: w.secondNode}); !errors.Is(err, errPackInputNotBuilt) {
		t.Errorf("a pack with no decisions built: %v; want errPackInputNotBuilt", err)
	}
}

// Both real packs get Trust inputs built from their own bytes under the same shared logins and screen; which inputs each has is what its own data gives.
func TestBothRealPacksGetTheirOwnTrustInputsBuilt(t *testing.T) {
	t.Parallel()
	router, reg, _ := packInputsFixture(t)
	w := twIn(t)
	base := trustInputsIn{Tenants: []string{"ten_aa"}, Pools: tiPools(t, "ten_aa"), Timeout: time.Second, Clock: w.Clock, Screen: w.Screen, OwnershipReader: w.OwnershipReader, ReconcileTimeout: time.Second,
		Payloads: &trustPayloads{pools: tiPools(t, "ten_aa"), maxBytes: 1 << 20}}
	byRef, ins, err := buildPerPackInputs(base, router, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{realPacks[0].ref, realPacks[1].ref} {
		in, ok := byRef[ref]
		if !ok || len(ins[ref].Verified.Pack) == 0 {
			t.Fatalf("%s: no inputs were built", ref)
		}
		if in.Evidence == nil || in.Policies == nil || in.Reconciler == nil || in.Clocks == nil {
			t.Errorf("%s: Evidence %v Policies %v Reconciler %v Clocks %v; want each built from the pack's own data", ref, in.Evidence != nil, in.Policies != nil, in.Reconciler != nil, in.Clocks != nil)
		}
	}
}

// A pack that declares a clock, in its book or on a trust profile, or that cannot be read, is never taken for a pack with none: Clocks stays a gap until its anchors are given (INV-19, INV-16).
func TestAPackIsTakenForOneWithNoClocksOnlyWhenItDeclaresNone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		pack string
		want bool
	}{
		"none":                 {`{"clocks":[],"trust_profiles":[{"clocks":[]}]}`, true},
		"book clock":           {`{"clocks":[{}],"trust_profiles":[]}`, false},
		"profile clock":        {`{"clocks":[],"trust_profiles":[{"clocks":["c"]}]}`, false},
		"not a pack":           {`not json`, false},
		"no clocks key at all": {`{}`, true},
	} {
		if got := packDeclaresNoClocks([]byte(tc.pack)); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// gw1-run-28: the process's list entities are the single pack's, so a pack of the tenant's set that was handed them read the wrong lists and, declaring no clock, got no Clocks at all
// (PACK_CLOCKS_NOT_BUILT). Each pack's lists are its own, from its own mapping and descriptors (A545, INV-16; REQ-TRU-006).
func TestAPackOfTheSetNeverReadsTheProcessesListEntitiesAndEveryRealPackGetsClocks(t *testing.T) {
	t.Parallel()
	router, reg, _ := packInputsFixture(t)
	w := twIn(t)
	base := trustInputsIn{Tenants: []string{"ten_aa"}, Pools: tiPools(t, "ten_aa"), Timeout: time.Second, Clock: w.Clock, Screen: w.Screen, OwnershipReader: w.OwnershipReader, ReconcileTimeout: time.Second,
		Payloads: &trustPayloads{pools: tiPools(t, "ten_aa"), maxBytes: 1 << 20}, ListEntities: tiLists()}
	byRef, ins, err := buildPerPackInputs(base, router, reg)
	if err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{realPacks[0].ref, realPacks[1].ref} {
		if _, own := ins[ref].ListEntities["complaint_ref"]; own && ref == realPacks[1].ref {
			t.Errorf("%s: read the process's list entity", ref)
		}
		if byRef[ref].Clocks == nil {
			t.Errorf("%s: no Clocks built", ref)
		}
	}
}
