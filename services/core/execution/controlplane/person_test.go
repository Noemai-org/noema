package controlplane_test

// UI-08 slice 2 (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001, REQ-SEC-004; INV-03, INV-11, INV-12; A2021, A2023; SYNTHETIC): a person's own act. The one-time ID of the action their token was bound to is spent in
// the SAME transaction as the brake change and its Record events, so a replay is refused and writes nothing, a change that fails spends nothing, and the Record names the verified person.

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

const ota1 = "ota_AAAAAAAAAAAAAAAAAAAAAA" // SYNTHETIC one-time IDs
const ota2 = "ota_BBBBBBBBBBBBBBBBBBBBBB"

func personCaller(id string) controlplane.Caller {
	return controlplane.Caller{Role: controlplane.RoleAdmin, PrincipalID: "synthetic.alice", Person: &controlplane.Person{TokenID: id}}
}

func (w *world) withClock() {
	w.sw.Clock = w.clk
}

func (w *world) spent(tenant, id string) bool {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM operator_token_spent WHERE tenant_id = $1 AND token_id = $2`, tenant, id).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n == 1
}

func TestAPersonStopsTheTenantAndTheRecordNamesThemAndTheTokenIsSpent(t *testing.T) { // REQ-AUD-001, A2021
	w := newWorld(t)
	w.withClock()
	if err := w.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); err != nil {
		t.Fatalf("set: %v", err)
	}
	ev := w.events(tenantA)
	if !w.on(tenantA) || len(ev) != 1 || ev[0].EventType != "KILL_SWITCH_CHANGED" || ev[0].Actor != "operator:synthetic.alice" || ev[0].Payload["role"] != "OPERATOR" {
		t.Fatalf("on=%v events=%+v", w.on(tenantA), ev)
	}
	if !w.spent(tenantA, ota1) {
		t.Fatal("the one-time ID was not spent with the change")
	}
}

func TestAPersonReleasesTheTenantAndTheSecondUseOfTheSameIDIsRefusedAndWritesNothing(t *testing.T) { // A2021 replay
	w := newWorld(t)
	w.withClock()
	w.setAs(tenantA, true)
	if err := w.sw.Clear(ctx(t), tenantA, corr, personCaller(ota1)); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if w.on(tenantA) || !equal(kinds(w.events(tenantA)), []string{"KILL_SWITCH_CHANGED", "SECURITY_EVENT:KILL_SWITCH_CLEARED"}) {
		t.Fatalf("on=%v events=%v", w.on(tenantA), kinds(w.events(tenantA)))
	}
	w.setAs(tenantA, true)
	before := len(w.events(tenantA))
	err := w.sw.Clear(ctx(t), tenantA, corr, personCaller(ota1))
	if !errors.Is(err, controlplane.ErrTokenReplayed) {
		t.Fatalf("a spent ID: %v, want ErrTokenReplayed", err)
	}
	if !w.on(tenantA) || len(w.events(tenantA)) != before {
		t.Fatal("a replay changed the switch or wrote an event")
	}
	// the same ID, spent for a Set, is spent for a Clear too: one ID, one action
	if err := w.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); !errors.Is(err, controlplane.ErrTokenReplayed) {
		t.Fatalf("a spent ID used for another act: %v", err)
	}
}

func TestAFailedChangeSpendsNothingBecauseTheSpendAndTheEventAreOneTransaction(t *testing.T) { // EC-E16, A2021 "spent in the SAME transaction"
	w := newWorld(t)
	w.withClock()
	w.fail.set(true)
	if err := w.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); err == nil {
		t.Fatal("the Record refused the event and the change was made")
	}
	if w.on(tenantA) || w.spent(tenantA, ota1) || len(w.events(tenantA)) != 0 {
		t.Fatalf("on=%v spent=%v events=%d: a failed change left a trace", w.on(tenantA), w.spent(tenantA, ota1), len(w.events(tenantA)))
	}
	w.fail.set(false)
	if err := w.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); err != nil {
		t.Fatalf("the same ID after the failure: %v", err)
	}
}

func TestTwoAtOnceWithOneIDMakeExactlyOneChange(t *testing.T) { // concurrency
	w := newWorld(t)
	w.withClock()
	w.setAs(tenantA, true)
	var wg sync.WaitGroup
	errs := make([]error, 8)
	for i := range errs {
		wg.Add(1)
		go func() { defer wg.Done(); errs[i] = w.sw.Clear(ctx(t), tenantA, corr, personCaller(ota1)) }()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case !errors.Is(e, controlplane.ErrTokenReplayed):
			t.Errorf("unexpected: %v", e)
		}
	}
	if ok != 1 || len(w.events(tenantA)) != 2 {
		t.Fatalf("%d succeeded, %d events; want 1 and 2", ok, len(w.events(tenantA)))
	}
}

func TestAnIDIsOfItsTenantAndAPersonNeedsAClockAndAWellFormedName(t *testing.T) { // INV-12
	w := newWorld(t)
	w.withClock()
	if err := w.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); err != nil {
		t.Fatal(err)
	}
	if err := w.sw.Set(ctx(t), tenantB, corr, personCaller(ota1)); err != nil || !w.on(tenantB) {
		t.Fatalf("the same ID in another tenant: %v", err) // the ID is the tenant's own (migration 0082)
	}
	for name, c := range map[string]controlplane.Caller{
		"empty token":  {Role: controlplane.RoleAdmin, PrincipalID: "synthetic.alice", Person: &controlplane.Person{}},
		"bad token":    {Role: controlplane.RoleAdmin, PrincipalID: "synthetic.alice", Person: &controlplane.Person{TokenID: "x y"}},
		"no principal": {Role: controlplane.RoleAdmin, Person: &controlplane.Person{TokenID: ota2}},
		"colon":        {Role: controlplane.RoleAdmin, PrincipalID: "a:b", Person: &controlplane.Person{TokenID: ota2}},
		"verify role":  {Role: controlplane.RoleVerify, PrincipalID: "synthetic.alice", Person: &controlplane.Person{TokenID: ota2}},
	} {
		if err := w.sw.Set(ctx(t), tenantA, corr, c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	w2 := newWorld(t) // no clock set
	if err := w2.sw.Set(ctx(t), tenantA, corr, personCaller(ota1)); !errors.Is(err, controlplane.ErrConfig) {
		t.Fatalf("a person's act with no clock: %v", err)
	}
}

func TestAPersonEngagesAndClearsAScopeWithTheSameRules(t *testing.T) { // A1959, A2023
	w := newWorld(t)
	w.withClock()
	if err := w.sw.Engage(ctx(t), tenantA, corr, capabilityScope, personCaller(ota1)); err != nil {
		t.Fatal(err)
	}
	if err := w.sw.Engage(ctx(t), tenantA, corr, capabilityScope, personCaller(ota1)); !errors.Is(err, controlplane.ErrTokenReplayed) {
		t.Fatalf("a replayed engage: %v", err)
	}
	if err := w.sw.Disengage(ctx(t), tenantA, corr, capabilityScope, personCaller(ota2)); err != nil {
		t.Fatal(err)
	}
	ev := w.events(tenantA)
	if !equal(kinds(ev), []string{"KILL_SWITCH_CHANGED", "KILL_SWITCH_CHANGED", "SECURITY_EVENT:KILL_SWITCH_CLEARED"}) || ev[2].Actor != "operator:synthetic.alice" {
		t.Fatalf("events %v / %+v", kinds(ev), ev)
	}
	if w.engaged(tenantA, capabilityScope) || !w.spent(tenantA, ota2) {
		t.Fatal("the scope is still engaged, or the clear spent no ID")
	}
	_ = time.Second
}

func TestACertificateAloneCanNeverClearBecauseARefusedClearIsRecordedAndNothingChanges(t *testing.T) { // A2023: the listener gives no certificate-only clear; the Record of the refusal
	w := newWorld(t)
	w.withClock()
	w.setAs(tenantA, true)
	if err := w.sw.RecordClearRefused(ctx(t), tenantA, corr, admin, "PERSON_REQUIRED"); err != nil {
		t.Fatal(err)
	}
	ev := w.events(tenantA)
	if !w.on(tenantA) || len(ev) != 1 || ev[0].EventType != "SECURITY_EVENT" || ev[0].Kind != "KILL_SWITCH_CLEAR_REFUSED" || ev[0].Payload["reason"] != "PERSON_REQUIRED" {
		t.Fatalf("on=%v events=%+v", w.on(tenantA), ev)
	}
}
