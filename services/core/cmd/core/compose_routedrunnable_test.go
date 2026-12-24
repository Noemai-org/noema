package main

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/intakeadapters"
)

// SYNTHETIC fixtures only (AGENT-25). GW1 (gw1-run-23): the first evaluation of a write asks the graph of the pack that declares the intent node, as the tenant's set has it, not the one
// single pack's (a node of the second pack was NO_GRAPH). Proves REQ-TRU-002, INV-16, A511, A1359.

type fixedRunnable struct {
	ids []string
	err error
}

func (f fixedRunnable) Runnable(context.Context, intake.RunnableQuery) ([]string, error) {
	return f.ids, f.err
}

func twoPackRouter() *packRouter {
	return &packRouter{tenants: map[string]tenantRoutes{"ten_aa": {
		packs: map[string]routedPack{"pk_one": {Ref: "pk_one"}, "pk_two": {Ref: "pk_two"}},
		caps:  map[string]string{},
		nodes: map[string]string{"one.node": "pk_one", "two.node": "pk_two"},
	}}}
}

func TestARunnableQueryGoesToThePackThatDeclaresTheIntentNode(t *testing.T) {
	r := routedRunnable{router: twoPackRouter(), byRef: map[string]intake.Runnable{"pk_one": fixedRunnable{ids: []string{"one.step"}}, "pk_two": fixedRunnable{ids: []string{"two.step"}}}, single: fixedRunnable{err: errors.New("no graph")}}
	for node, want := range map[string]string{"one.node": "one.step", "two.node": "two.step"} {
		got, err := r.Runnable(context.Background(), intake.RunnableQuery{TenantID: "ten_aa", IntentNode: node})
		if err != nil || !slices.Equal(got, []string{want}) {
			t.Fatalf("%s: %v %v", node, got, err)
		}
	}
	if _, err := r.Runnable(context.Background(), intake.RunnableQuery{TenantID: "ten_aa", IntentNode: "no.node"}); err == nil {
		t.Fatal("a node no pack of the tenant declares was answered")
	}
}

// Both real packs of a tenant's set have a runnable of their own: a node of either is never refused as "no inputs built" (GW1, A1359; REQ-TRU runnable question, INV-03).
func TestEveryNodeOfTheRealPacksHasAPackRunnableBuilt(t *testing.T) {
	router, reg, _ := packInputsFixture(t)
	w := twIn(t)
	base := trustInputsIn{Tenants: []string{"ten_aa"}, Pools: tiPools(t, "ten_aa"), Timeout: time.Second, Clock: w.Clock, Screen: w.Screen, OwnershipReader: w.OwnershipReader, ReconcileTimeout: time.Second,
		Payloads: &trustPayloads{pools: tiPools(t, "ten_aa"), maxBytes: 1 << 20}}
	byRef, _, err := buildPerPackInputs(base, router, reg)
	if err != nil {
		t.Fatal(err)
	}
	facts := map[string]intakeadapters.FactSource{}
	for ref, in := range byRef {
		facts[ref] = in.PolicyFacts
	}
	r, err := routedNodeRunnables(router, facts, fixedRunnable{})
	if err != nil {
		t.Fatal(err)
	}
	for node := range router.tenants["ten_aa"].nodes {
		_, err := r.Runnable(context.Background(), intake.RunnableQuery{TenantID: "ten_aa", IntentNode: node})
		if errors.Is(err, errPackInputNotBuilt) {
			t.Errorf("node %q: refused as no inputs built", node)
		}
	}
}

// A stopped decision names which part of the pack's own decisions was not built, and each such part is still "not built" (GW1, A1368; INV-16).
func TestAStoppedDecisionNamesThePartOfThePacksDecisionsThatWasNotBuilt(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"intents": {errPackIntentsNotBuilt, "PACK_INTENTS_NOT_BUILT"}, "planner": {errPackPlannerNotBuilt, "PACK_PLANNER_NOT_BUILT"},
		"confirmations": {errPackConfirmationsNotBuilt, "PACK_CONFIRMATIONS_NOT_BUILT"}, "recorder": {errPackRecorderNotBuilt, "PACK_RECORDER_NOT_BUILT"},
		"runnable": {errPackRunnableNotBuilt, "PACK_RUNNABLE_NOT_BUILT"}, "ownership": {errPackOwnershipNotBuilt, "PACK_OWNERSHIP_NOT_BUILT"}, "evidence": {errPackEvidenceNotBuilt, "PACK_EVIDENCE_NOT_BUILT"},
		"reconciler": {errPackReconcilerNotBuilt, "PACK_RECONCILER_NOT_BUILT"}, "policies": {errPackPoliciesNotBuilt, "PACK_POLICIES_NOT_BUILT"}, "clocks": {errPackClocksNotBuilt, "PACK_CLOCKS_NOT_BUILT"},
	} {
		if !errors.Is(tc.err, errPackInputNotBuilt) {
			t.Errorf("%s: is not an input not built", name)
		}
		if got := recordSentinel(tc.err); got != tc.want {
			t.Errorf("%s: named %q, want %q", name, got, tc.want)
		}
	}
}
