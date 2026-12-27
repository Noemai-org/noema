package portread_test

// EVD-07 slices 1 and 2 (A1766, A1800; REQ-CTX-001, REQ-CTX-004; INV-12, INV-21): the transaction read takes the generic port's Scope; PortScoped gives readseal the same over the case lists. It must change nothing: the
// same scope reaches every port, and the same answers give the same items and the same observations as a direct call. All data is SYNTHETIC.

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

var portScope = sourceread.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}

// The transaction read takes the port's Scope itself (EVD-07 slice 2): the session's tenant and principal reach every port of the connector unchanged (INV-12).
func TestTheTransactionReadHandsTheSessionsScopeToEveryPortUnchanged(t *testing.T) {
	p, rec := healthy(), &recorder{}
	items, err := run(t, reader(p, rec))
	if err != nil || len(items) != 3 || len(p.calls) != 3 || len(p.scopes) != 3 || p.calls[0] == p.calls[1] || p.calls[1] == p.calls[2] || p.calls[0] == p.calls[2] {
		t.Fatalf("err %v, items %d, calls %v; want nil, 3 and one call of each port", err, len(items), p.calls)
	}
	for i, s := range p.scopes {
		if s != scope {
			t.Errorf("port %s was called with scope %+v, want the session's %+v unchanged (INV-12)", p.calls[i], s, scope)
		}
	}
}

func TestPortScopedReadsTheCaseListsExactlyAsTheReaderDoes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	d, v := csNew(), csNew()
	direct, derr := d.r.ReadCases(ctx, scope, "corr_synthetic", "TX1")
	via, verr := portread.PortScoped{Reader: v.r}.ReadCases(ctx, portScope, "corr_synthetic", "TX1")
	if derr != nil || verr != nil || len(via) != 2 {
		t.Fatalf("direct err %v, port-scoped err %v, items %d; want nil, nil, 2", derr, verr, len(via))
	}
	if !reflect.DeepEqual(direct, via) || !reflect.DeepEqual(d.rec.got, v.rec.got) || !reflect.DeepEqual(d.cases.queries, v.cases.queries) || !reflect.DeepEqual(d.records.queries, v.records.queries) {
		t.Error("the port-scoped case read differs from the direct read")
	}
}

func TestPortScopedRefusesAnIncompleteScopeAsTheReaderDoes(t *testing.T) { // INV-12: nothing is read for a scope that names no principal
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for name, s := range map[string]sourceread.Scope{"no principal": {TenantID: "ten_aa"}, "no tenant": {PrincipalID: "usr_ab12"}} {
		p, rec := healthy(), &recorder{}
		if items, err := reader(p, rec).ReadTransaction(ctx, s, "corr_synthetic", "TX1"); err == nil || items != nil || len(p.calls) != 0 || len(rec.got) != 0 {
			t.Errorf("%s: items %v, err %v, calls %v; want an error and nothing read", name, items, err, p.calls)
		}
		g := csNew()
		if items, err := (portread.PortScoped{Reader: g.r}).ReadCases(ctx, s, "corr_synthetic", "TX1"); err == nil || items != nil || len(g.cases.queries) != 0 {
			t.Errorf("%s: case items %v, err %v; want an error and nothing read", name, items, err)
		}
	}
}
