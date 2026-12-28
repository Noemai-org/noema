package main

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// lateConfirm is one pack's Confirmations port that knows a late ACCEPT.
type lateConfirm struct {
	plainConfirm
	id string
}

func (l lateConfirm) LateAccept(context.Context, intake.AdmittedIntent, string) (intake.Confirmation, bool, error) {
	return intake.Confirmation{Status: intake.ConfirmationRefused, RequestID: l.id}, true, nil
}

// US-18 (REQ-TRU-009, INV-25): a late ACCEPT is looked up under the pack that declares the intent's node, never under another; a pack whose port cannot say is an error, not "nobody accepted".
func TestTheRoutedConfirmationsAskTheIntentsOwnPackAboutALateAccept(t *testing.T) {
	t.Parallel()
	w := newTwoPackWorld(t)
	parts := func(c intake.Confirmations) decisionParts {
		return decisionParts{Intents: taggedDecisions{"x"}, Planner: taggedDecisions{"x"}, Confirmations: c, Recorder: taggedDecisions{"x"}}
	}
	r, err := newRoutedDecisions(w.router, fixedIntentNodes{}, map[string]decisionParts{w.firstRef: parts(lateConfirm{id: "cfr_own"}), w.secondRef: parts(plainConfirm{})})
	if err != nil {
		t.Fatal(err)
	}
	ask := func(node string) (intake.Confirmation, bool, error) {
		p, ok := any(r).(interface {
			LateAccept(context.Context, intake.AdmittedIntent, string) (intake.Confirmation, bool, error)
		})
		if !ok {
			t.Fatal("the routed port cannot say that an ACCEPT came late")
		}
		return p.LateAccept(context.Background(), intake.AdmittedIntent{TenantID: w.tenant, IntentNode: node}, "sha256:ff")
	}
	if got, late, err := ask(w.firstNode); err != nil || !late || got.RequestID != "cfr_own" {
		t.Errorf("the intent's own pack: %+v, late %v, %v", got, late, err)
	}
	if _, late, err := ask(w.secondNode); err == nil || late || !errors.Is(err, errPackConfirmationsNotBuilt) {
		t.Errorf("a pack that cannot say: late %v, %v; want an error", late, err)
	}
	if _, late, err := ask("node.of.no.pack"); err == nil || late {
		t.Errorf("a node no pack declares: late %v, %v; want an error", late, err)
	}
}
