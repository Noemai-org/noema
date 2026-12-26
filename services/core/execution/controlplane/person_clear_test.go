package controlplane_test

// A2268 (REQ-EXE-008, REQ-OPS-002, REQ-AUD-001; INV-03, INV-11, INV-12, INV-17): the control plane itself asks for the person, so a caller inside the process cannot clear a stop without one, whatever its role. All data is
// SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/controlplane"
)

// clears are the two acts that start Noema again.
func (w *world) clears() map[string]func(context.Context, controlplane.Caller) error {
	return map[string]func(context.Context, controlplane.Caller) error{
		"the tenant's switch": func(c context.Context, by controlplane.Caller) error { return w.sw.Clear(c, tenantA, corr, by) },
		"a scope": func(c context.Context, by controlplane.Caller) error {
			return w.sw.Disengage(c, tenantA, corr, principalScope, by)
		},
	}
}

func (w *world) spentTokens() int {
	w.t.Helper()
	var n int
	if err := w.admin.QueryRow(ctx(w.t), `SELECT count(*) FROM operator_token_spent`).Scan(&n); err != nil {
		w.t.Fatal(err)
	}
	return n
}

func TestOnlyAPersonWhoMayAndSignedInFreshlyClearsAStop(t *testing.T) {
	by := func(change func(*controlplane.Caller)) controlplane.Caller {
		c := signedIn()
		change(&c)
		return c
	}
	for name, c := range map[string]struct {
		by     controlplane.Caller
		want   error
		reason string
	}{
		"a certificate alone":       {by(func(c *controlplane.Caller) { c.Person = nil }), controlplane.ErrPersonRequired, "PERSON_REQUIRED"},
		"a person with no right":    {by(func(c *controlplane.Caller) { c.Person.MayClear = false }), controlplane.ErrNotPermitted, "NOT_PERMITTED"},
		"a sign-in that is not new": {by(func(c *controlplane.Caller) { c.Person.FreshSignIn = false }), controlplane.ErrStepUpRequired, "STEP_UP_REQUIRED"},
		"the zero person":           {by(func(c *controlplane.Caller) { c.Person = &controlplane.Person{TokenID: "tok_zero"} }), controlplane.ErrNotPermitted, "NOT_PERMITTED"},
	} {
		w := newWorld(t)
		w.engageBoth()
		w.setAs(tenantA, true)
		before := len(w.events(tenantA))
		for act, clear := range w.clears() {
			if err := clear(ctx(t), c.by); !errors.Is(err, c.want) || !errors.Is(err, controlplane.ErrForbidden) {
				t.Errorf("%s, %s: %v; want %v", name, act, err, c.want)
			}
		}
		if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || w.spentTokens() != 0 {
			t.Fatalf("%s: tenant on %v, scope engaged %v, %d tokens spent; want nothing changed", name, w.on(tenantA), w.engaged(tenantA, principalScope), w.spentTokens())
		}
		ev := w.events(tenantA)[before:]
		if got := kinds(ev); !equal(got, []string{"SECURITY_EVENT:KILL_SWITCH_CLEAR_REFUSED", "SECURITY_EVENT:KILL_SWITCH_CLEAR_REFUSED"}) {
			t.Fatalf("%s: events %v; want each refusal on the Record and nothing else", name, got)
		}
		for _, e := range ev {
			if e.Payload["reason"] != c.reason || e.Payload["requested"] != "clear" {
				t.Errorf("%s: payload %v; want the reason %s", name, e.Payload, c.reason)
			}
		}
	}
}

func TestAPersonsTokenClearsOneStopOnce(t *testing.T) { // INV-17
	w := newWorld(t)
	w.engageBoth()
	w.setAs(tenantA, true)
	c := signedIn()
	if err := w.sw.Clear(ctx(t), tenantA, corr, c); err != nil || w.on(tenantA) {
		t.Fatalf("clear: %v, on %v", err, w.on(tenantA))
	}
	w.setAs(tenantA, true)
	n := len(w.events(tenantA))
	for act, clear := range w.clears() {
		if err := clear(ctx(t), c); !errors.Is(err, controlplane.ErrTokenReplayed) {
			t.Errorf("%s with a used token: %v; want ErrTokenReplayed", act, err)
		}
	}
	if !w.on(tenantA) || !w.engaged(tenantA, principalScope) || len(w.events(tenantA)) != n || w.spentTokens() != 1 {
		t.Fatalf("on %v, engaged %v, %d new events, %d tokens; want nothing changed by the replays", w.on(tenantA), w.engaged(tenantA, principalScope), len(w.events(tenantA))-n, w.spentTokens())
	}
}

func TestACertificateStillStops(t *testing.T) { // A2165: stopping needs no person
	w := newWorld(t)
	if err := errors.Join(w.sw.Set(ctx(t), tenantA, corr, admin), w.sw.Engage(ctx(t), tenantA, corr, principalScope, admin)); err != nil || !w.on(tenantA) || !w.engaged(tenantA, principalScope) {
		t.Fatalf("%v; tenant on %v, scope engaged %v", err, w.on(tenantA), w.engaged(tenantA, principalScope))
	}
}
