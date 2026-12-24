package portread_test

// EVD-07 slice 1 (A1766, A1800; REQ-CTX-001, REQ-CTX-004; INV-12, INV-21): PortScoped gives readseal the generic port's Scope over this adapter-typed Reader. It must change nothing: the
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

func TestPortScopedReadsTheTransactionExactlyAsTheReaderDoes(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	directPorts, directRec := healthy(), &recorder{}
	direct, derr := reader(directPorts, directRec).ReadTransaction(ctx, scope, "corr_synthetic", "TX1")
	viaPorts, viaRec := healthy(), &recorder{}
	via, verr := portread.PortScoped{Reader: reader(viaPorts, viaRec)}.ReadTransaction(ctx, portScope, "corr_synthetic", "TX1")
	if derr != nil || verr != nil || len(via) != 3 {
		t.Fatalf("direct err %v, port-scoped err %v, items %d; want nil, nil, 3", derr, verr, len(via))
	}
	if !reflect.DeepEqual(direct, via) || !reflect.DeepEqual(directRec.got, viaRec.got) || !reflect.DeepEqual(directPorts.calls, viaPorts.calls) {
		t.Error("the port-scoped read differs from the direct read")
	}
	for i, s := range viaPorts.scopes {
		if s != scope {
			t.Errorf("port %s was called with scope %+v, want the session's %+v unchanged (INV-12)", viaPorts.calls[i], s, scope)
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
		if items, err := (portread.PortScoped{Reader: reader(p, rec)}).ReadTransaction(ctx, s, "corr_synthetic", "TX1"); err == nil || items != nil || len(p.calls) != 0 || len(rec.got) != 0 {
			t.Errorf("%s: items %v, err %v, calls %v; want an error and nothing read", name, items, err, p.calls)
		}
		g := csNew()
		if items, err := (portread.PortScoped{Reader: g.r}).ReadCases(ctx, s, "corr_synthetic", "TX1"); err == nil || items != nil || len(g.cases.queries) != 0 {
			t.Errorf("%s: case items %v, err %v; want an error and nothing read", name, items, err)
		}
	}
}
