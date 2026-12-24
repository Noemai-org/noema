package controlplane_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11; A835, A866; SYNTHETIC): engaging one scope narrower than the tenant. The row, its Record event and the caller's name are one
// transaction; a scope never touches the tenant switch or another scope; engaging twice is allowed and the repeat writes no new Record row (A866).

import (
	"context"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

var controlplaneNoCaller = controlplane.Caller{}

var principalScope = brake.Scope{Kind: brake.Principal, Key: "usr_p1"}

func (w *world) engaged(tenant string, sc brake.Scope) bool {
	w.t.Helper()
	var on bool
	err := w.admin.QueryRow(ctx(w.t), `SELECT COALESCE((SELECT engaged FROM kill_switch_scope WHERE tenant_id = $1 AND scope_kind = $2 AND scope_key = $3), false)`, tenant, string(sc.Kind), sc.Key).Scan(&on)
	if err != nil {
		w.t.Fatal(err)
	}
	return on
}

func TestEngagingAScopeRecordsTheCallerAndTheScopeAndTouchesNothingElse(t *testing.T) { // REQ-EXE-008, A866
	w := newWorld(t)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err != nil {
		t.Fatalf("engage: %v", err)
	}
	if !w.engaged(tenantA, principalScope) || w.engaged(tenantB, principalScope) || w.on(tenantA) {
		t.Fatalf("scope A %v, scope B %v, tenant A switch %v; want only scope A engaged", w.engaged(tenantA, principalScope), w.engaged(tenantB, principalScope), w.on(tenantA))
	}
	ev := w.events(tenantA)
	if got := kinds(ev); !equal(got, []string{"KILL_SWITCH_CHANGED"}) {
		t.Fatalf("events = %v", got)
	}
	p := ev[0].Payload
	if ev[0].Actor != "admin:"+person || p["kill_switch"] != true || p["previous"] != false || p["scope_kind"] != "PRINCIPAL" || p["scope_key"] != "usr_p1" {
		t.Fatalf("event %+v", ev[0])
	}
}

// A866 (SR's finding on noema#1157): an idempotent repeat is a 200 with no new Record row. The first engage wrote the one event; the repeat changes no state, so it appends nothing, and the
// scope stays engaged. This replaces the earlier test of the same case, which asserted a second row with previous true; that row is what A866 rules out (disclosed in the pull request).
func TestEngagingAnEngagedScopeIsAllowedAndWritesNoNewRecordRow(t *testing.T) { // A866: idempotent
	w := newWorld(t)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err != nil {
		t.Fatalf("engage: %v", err)
	}
	before := w.events(tenantA)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err != nil {
		t.Fatalf("a repeat engage is allowed: %v", err)
	}
	after := w.events(tenantA)
	if len(before) != 1 || len(after) != 1 || after[0].Payload["previous"] != false {
		t.Fatalf("the Record is unchanged by a repeat: before %+v, after %+v", before, after)
	}
	if !w.engaged(tenantA, principalScope) {
		t.Fatal("the scope stays engaged")
	}
}

// A866: a repeat changes nothing, so it needs no Record append and succeeds even when the Record cannot take an event; a first engage still refuses then (EC-E16, the next test).
func TestARepeatEngageNeedsNoRecordAppend(t *testing.T) { // A866, EC-E16
	w := newWorld(t)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err != nil {
		t.Fatalf("engage: %v", err)
	}
	w.fail.set(true)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err != nil {
		t.Fatalf("a repeat engage appends nothing, so a failing Record does not stop it: %v", err)
	}
	if !w.engaged(tenantA, principalScope) {
		t.Fatal("the scope stays engaged")
	}
}

func TestAScopeDoesNotEngageWhenTheRecordCannotTakeTheEvent(t *testing.T) { // EC-E16
	w := newWorld(t)
	w.fail.set(true)
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin); err == nil {
		t.Fatal("engage succeeded with the Record down")
	}
	if w.engaged(tenantA, principalScope) {
		t.Fatal("the scope engaged without its event")
	}
}

func TestOnlyTheKnownScopeKindsEngageAndAnUnidentifiedCallerWritesNothing(t *testing.T) { // A866, ErrCaller
	w := newWorld(t)
	if err := w.sw.Engage(ctx(t), tenantA, corr, brake.Scope{Kind: brake.Tenant}, admin); err == nil {
		t.Error("the tenant scope engaged through the scoped route")
	}
	if err := w.sw.Engage(ctx(t), tenantA, corr, principalScope, controlplaneNoCaller); err == nil {
		t.Error("an unidentified caller engaged a scope")
	}
	if n := len(w.events(tenantA)); n != 0 {
		t.Fatalf("%d events, want none", n)
	}
}

// As TestAnActWithoutACallersDeadlineIsMadeAndRecorded, for a scope (REQ-EXE-008, REQ-OPS-002).
func TestEngagingAScopeWithoutACallersDeadlineIsMadeAndRecorded(t *testing.T) {
	w := newWorld(t)
	if err := w.sw.Engage(context.Background(), tenantA, corr, principalScope, admin); err != nil || !w.engaged(tenantA, principalScope) {
		t.Fatalf("engage: %v; engaged %v, want engaged", err, w.engaged(tenantA, principalScope))
	}
	if got := kinds(w.events(tenantA)); !equal(got, []string{"KILL_SWITCH_CHANGED"}) {
		t.Errorf("events = %v; want one KILL_SWITCH_CHANGED", got)
	}
}
