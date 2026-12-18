package main

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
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
