package oidc_test

// UI-08 (REQ-SEC-001, INV-16; SR on noema#1828): the pending store keeps one bound for the anonymous sign-ins and its own bound for the sign-ins begun for an action, each evicting only its own oldest, so
// anonymous traffic can never push out a pending action sign-in and an action never takes the place of an anonymous one. The bound of both is MaxPending (no new value). SYNTHETIC.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/console/oidc"
)

func TestAnonymousSignInsNeverEvictAPendingActionSignIn(t *testing.T) {
	r := newRig(t, "ES256", func(c *oidc.Config) { c.MaxPending = 2 })
	r.p.AddPerson("alice", alice)
	id, u := r.beginAction(t, actionNonce, true) // the oldest entry of the store
	for i := 0; i < 5; i++ {                     // the anonymous bound is passed over and over
		r.clk.Add(time.Second)
		_, _ = r.begin(t)
	}
	code, state := r.browse(t, u.String(), "alice")
	if _, err := r.cl.CompleteAction(context.Background(), id, state, code); err != nil {
		t.Fatalf("the action sign-in was evicted by anonymous sign-ins: %v", err)
	}
}

func TestEachKindOfSignInIsBoundedByItself(t *testing.T) {
	r := newRig(t, "ES256", func(c *oidc.Config) { c.MaxPending = 2 })
	r.p.AddPerson("alice", alice)
	first, u1 := r.beginAction(t, actionNonce, true)
	r.clk.Add(time.Second)
	_, _ = r.beginAction(t, actionNonce, true)
	r.clk.Add(time.Second)
	_, _ = r.beginAction(t, actionNonce, true) // the oldest action sign-in is dropped, and only an action sign-in
	for i := 0; i < 3; i++ {
		r.clk.Add(time.Second)
		_, _ = r.begin(t)
	}
	if got := r.cl.Pending(); got != 4 {
		t.Errorf("pending = %d, want 2 action and 2 anonymous", got)
	}
	code, state := r.browse(t, u1.String(), "alice")
	if got, err := r.cl.CompleteAction(context.Background(), first, state, code); err == nil {
		t.Errorf("the oldest action sign-in survived the action bound: %+v", got)
	}
}
