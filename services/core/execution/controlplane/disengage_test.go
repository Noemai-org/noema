package controlplane_test

// EXE-12 (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11, INV-12, INV-17; A1959, A866, Founder decision D5; SYNTHETIC): only an operator clears a scope. The clear, its Record events and the
// operator's name are one transaction; it never clears a wider or another scope; a repeat writes nothing; and the clear moves the scope's mark on (migration 0123), so a grant issued before it stays void.

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Noemai-org/noema/services/core/execution/brake"
	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

var capabilityScope = brake.Scope{Kind: brake.Capability, Key: "x.cap.alpha"}

func (w *world) engageBoth() {
	w.t.Helper()
	for _, sc := range []brake.Scope{principalScope, capabilityScope} {
		if err := w.sw.Engage(ctx(w.t), tenantA, corr, sc, admin); err != nil {
			w.t.Fatal(err)
		}
	}
}

func (w *world) lastEngaged(sc brake.Scope) (at time.Time) {
	w.t.Helper()
	if err := w.admin.QueryRow(ctx(w.t), `SELECT last_engaged_at FROM kill_switch_scope WHERE tenant_id = $1 AND scope_kind = $2 AND scope_key = $3`, tenantA, string(sc.Kind), sc.Key).Scan(&at); err != nil {
		w.t.Fatal(err)
	}
	return at
}

func TestAnOperatorClearsAScopeAndTheRecordNamesTheScopeAndTheOperator(t *testing.T) { // REQ-EXE-008, REQ-AUD-001
	w := newWorld(t)
	w.engageBoth()
	w.setAs(tenantA, true) // the whole tenant is stopped too: a scope's clear never clears a wider one
	at := w.lastEngaged(principalScope)
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, signedIn()); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if w.engaged(tenantA, principalScope) || !w.engaged(tenantA, capabilityScope) || !w.on(tenantA) {
		t.Fatalf("principal %v, capability %v, tenant %v; want only the principal scope clear", w.engaged(tenantA, principalScope), w.engaged(tenantA, capabilityScope), w.on(tenantA))
	}
	if got := w.lastEngaged(principalScope); !got.After(at) { // the scope was still stopped until this clear, so a grant issued before it stays dead
		t.Fatalf("the clear left the mark at %v (%v before it); want it moved on", got, at)
	}
	ev := w.events(tenantA)
	if got := kinds(ev); !equal(got, []string{"KILL_SWITCH_CHANGED", "KILL_SWITCH_CHANGED", "KILL_SWITCH_CHANGED", "SECURITY_EVENT:KILL_SWITCH_CLEARED"}) {
		t.Fatalf("events = %v", got)
	}
	changed, cleared := ev[2], ev[3]
	if changed.Actor != "operator:"+person || changed.Payload["kill_switch"] != false || changed.Payload["previous"] != true || changed.Payload["scope_kind"] != "PRINCIPAL" || changed.Payload["scope_key"] != "usr_p1" {
		t.Fatalf("KILL_SWITCH_CHANGED %+v", changed)
	}
	if cleared.Actor != "operator:"+person || cleared.Payload["scope_kind"] != "PRINCIPAL" || cleared.Payload["scope_key"] != "usr_p1" {
		t.Fatalf("KILL_SWITCH_CLEARED %+v", cleared)
	}
}

func TestOnlyAnOperatorClearsAScopeAndARefusalIsRecorded(t *testing.T) { // A1959, D5: the verification login may stop, never start again
	w := newWorld(t)
	w.engageBoth()
	verifier := controlplane.Caller{Role: controlplane.RoleVerify, PrincipalID: "chain-verify"}
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, verifier); !errors.Is(err, controlplane.ErrForbidden) {
		t.Fatalf("the verification role's clear: %v; want ErrForbidden", err)
	}
	ev := w.events(tenantA)
	if got := kinds(ev); !w.engaged(tenantA, principalScope) || !equal(got[2:], []string{"SECURITY_EVENT:KILL_SWITCH_CLEAR_REFUSED"}) || ev[2].Payload["scope_key"] != "usr_p1" {
		t.Fatalf("engaged %v, events %v; want the scope engaged and the refusal recorded with its scope", w.engaged(tenantA, principalScope), got)
	}
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, controlplaneNoCaller); !errors.Is(err, controlplane.ErrCaller) {
		t.Fatalf("an unidentified clear: %v; want ErrCaller", err)
	}
	if err := w.sw.Disengage(ctx(t), tenantA, corr, brake.Scope{Kind: brake.Tenant}, signedIn()); !errors.Is(err, brake.ErrScope) {
		t.Fatalf("the whole tenant through the scoped clear: %v; want ErrScope", err)
	}
	if err := w.sw.Disengage(ctx(t), tenantA, corr, brake.Scope{Kind: brake.Capability, Key: "NOT ONE"}, signedIn()); !errors.Is(err, brake.ErrScope) {
		t.Fatalf("a key that is not one: %v; want ErrScope", err)
	}
	if n := len(w.events(tenantA)); n != 3 {
		t.Fatalf("%d events; want no more than the refusal", n)
	}
	// the database is the second lock: no power's login clears a scope, whatever the process says
	for power, login := range map[string]*pgxpool.Pool{"trust": w.trust[tenantA], "execution": w.exec[tenantA]} {
		for _, stmt := range []string{`SELECT kill_switch_scope_apply_t('PRINCIPAL', 'usr_p1', false)`, `UPDATE kill_switch_scope SET engaged = false`} {
			if _, err := login.Exec(ctx(t), stmt); err == nil || !w.engaged(tenantA, principalScope) {
				t.Errorf("the %s login ran %q: err %v, engaged %v", power, stmt, err, w.engaged(tenantA, principalScope))
			}
		}
	}
}

func TestARepeatedClearAndAClearOfAScopeNeverEngagedWriteNothing(t *testing.T) { // A866
	w := newWorld(t)
	w.engageBoth()
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, signedIn()); err != nil {
		t.Fatal(err)
	}
	n := len(w.events(tenantA))
	w.fail.set(true) // a repeat appends nothing, so it needs no Record
	for _, sc := range []brake.Scope{principalScope, {Kind: brake.Principal, Key: "usr_never"}} {
		if err := w.sw.Disengage(ctx(t), tenantA, corr, sc, signedIn()); err != nil {
			t.Fatalf("%v: %v", sc, err)
		}
	}
	if got := len(w.events(tenantA)); got != n {
		t.Fatalf("%d events after the repeats; want %d", got, n)
	}
}

func TestAScopeStaysEngagedWhenTheRecordCannotTakeTheClear(t *testing.T) { // EC-E16
	w := newWorld(t)
	w.engageBoth()
	w.fail.set(true)
	if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, signedIn()); err == nil || !w.engaged(tenantA, principalScope) {
		t.Fatalf("err %v, engaged %v; want an error and the scope engaged", err, w.engaged(tenantA, principalScope))
	}
}

func TestARefusedClearThatTheRecordCannotTakeGivesBothErrors(t *testing.T) { // REQ-AUD-001: as Clear does: the caller is refused, and a refusal that left no trace is not hidden
	w := newWorld(t)
	w.engageBoth()
	w.fail.set(true)
	err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, controlplane.Caller{Role: controlplane.RoleVerify, PrincipalID: "chain-verify"})
	if !errors.Is(err, controlplane.ErrForbidden) || err.Error() == controlplane.ErrForbidden.Error() {
		t.Fatalf("%v; want ErrForbidden and the append's own error", err)
	}
	if !w.engaged(tenantA, principalScope) || len(w.events(tenantA)) != 2 {
		t.Fatalf("engaged %v, %d events; want nothing changed", w.engaged(tenantA, principalScope), len(w.events(tenantA)))
	}
}

func TestAnotherTenantsScopeIsNotCleared(t *testing.T) { // INV-12
	w := newWorld(t)
	w.engageBoth()
	if err := w.sw.Disengage(ctx(t), tenantB, corr, principalScope, signedIn()); err != nil {
		t.Fatal(err)
	}
	if !w.engaged(tenantA, principalScope) || len(w.events(tenantB)) != 0 {
		t.Fatalf("tenant A engaged %v, tenant B events %d; want A untouched and nothing changed in B", w.engaged(tenantA, principalScope), len(w.events(tenantB)))
	}
}

func TestClearsAtTheSameTimeRecordOneChange(t *testing.T) { // run with -race
	w := newWorld(t)
	w.engageBoth()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := w.sw.Disengage(ctx(t), tenantA, corr, principalScope, signedIn()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := len(w.events(tenantA)); n != 4 { // two engages, one change, one KILL_SWITCH_CLEARED
		t.Fatalf("%d events; want one clear recorded once", n)
	}
}
