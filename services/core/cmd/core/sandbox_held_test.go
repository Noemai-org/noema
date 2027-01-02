package main

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/cmd/ops/opslistener"
	"github.com/Noemai-org/noema/services/core/sandbox"
	trustheld "github.com/Noemai-org/noema/services/core/trust/held"
	"github.com/Noemai-org/noema/services/core/trust/modes"
	"github.com/Noemai-org/noema/services/core/trust/operator"
)

// SBX-02 (R41, UI-08; INV-03, INV-07, AGENT-22): the sandbox's decider is the confirmation store's decider. What it refuses is carried as the sandbox's own refusal, and a fault is never a recorded decision.
type uiDecider struct {
	err error
	got opslistener.HeldDecision
	tok string
	tn  string
}

func (u *uiDecider) Decide(_ context.Context, tenant, tok string, d opslistener.HeldDecision) (opslistener.HeldDecided, error) {
	u.tn, u.tok, u.got = tenant, tok, d
	return opslistener.HeldDecided{}, u.err
}

func TestTheSandboxDeciderSendsAnExactDecisionWithTheWordsAndNoObservation(t *testing.T) {
	u := &uiDecider{}
	if err := (heldDecider{D: u}).DecideHold(context.Background(), "ws_1", "tok", sandbox.HoldDecision{Ref: "inv_a", Version: "hv", Decision: "REFUSE", Reason: "no"}); err != nil {
		t.Fatal(err)
	}
	if u.tn != "ws_1" || u.tok != "tok" || u.got != (opslistener.HeldDecision{Ref: "inv_a", Version: "hv", Decision: "REFUSE", Reason: "no"}) {
		t.Fatalf("%+v", u)
	}
}

func TestTheDecidersRefusalsBecomeTheSandboxsAndAFaultNever(t *testing.T) {
	fault := errors.New("db down")
	for _, c := range []struct{ in, want error }{
		{trustheld.ErrStale, sandbox.ErrHoldChanged}, {trustheld.ErrExpired, sandbox.ErrHoldChanged}, {trustheld.ErrDecided, sandbox.ErrHoldChanged},
		{trustheld.ErrNotAllowed, sandbox.ErrNotAllowed}, {trustheld.ErrMakerChecker, sandbox.ErrNotAllowed}, {trustheld.ErrOverrideNotOffered, sandbox.ErrNotAllowed},
		{trustheld.ErrReason, sandbox.ErrReasonInvalid}, {opslistener.ErrHeldNotFound, sandbox.ErrHoldNotFound},
		{operator.ErrInvalid, sandbox.ErrStepUp}, {operator.ErrNotForThisRequest, sandbox.ErrStepUp}, {&modes.Refusal{Reason: "not step-up"}, sandbox.ErrStepUp},
		{fault, fault},
	} {
		err := (heldDecider{D: &uiDecider{err: c.in}}).DecideHold(context.Background(), "ws_1", "t", sandbox.HoldDecision{})
		if !errors.Is(err, c.want) {
			t.Errorf("%v became %v", c.in, err)
		}
		if c.want == fault {
			for _, s := range []error{sandbox.ErrHoldChanged, sandbox.ErrNotAllowed, sandbox.ErrStepUp, sandbox.ErrReasonInvalid, sandbox.ErrHoldNotFound} {
				if errors.Is(err, s) {
					t.Errorf("a fault became %v", s)
				}
			}
		}
	}
}
