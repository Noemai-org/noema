package request_test

// A798 (the Architect, 29 Nov 2026; interim, relayed; STM-01 follow-up of A740, A776; INV-19, INV-21): the verification binds the epoch STORED with the admitted intent the grant's decision
// was made on (Facts.Epoch), not a live read of the subject's case list. The same stored facts give the same request whatever the case system holds now, so a verification replays. A stored
// epoch that is missing (0) refuses the request: it is never 1 by default. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
)

func storedRig(epoch int) *rig {
	r := newRig()
	o := outcome()
	o.Bindings["subject_epoch"] = request.Source{Kind: request.FromEpoch}
	r.oc.out = o
	r.rd.facts.Epoch = epoch
	return r
}

func TestTheEpochStoredWithTheIntentIsTheEpochBound(t *testing.T) {
	got, err := storedRig(4).call()
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	if got.Bindings["subject_epoch"] != "4" {
		t.Errorf("subject_epoch = %q, want 4", got.Bindings["subject_epoch"])
	}
}

func TestTheSameStoredFactsGiveTheSameRequestEveryTime(t *testing.T) {
	r := storedRig(3)
	a, errA := r.call()
	b, errB := r.call()
	if errA != nil || errB != nil || a.Bindings["subject_epoch"] != "3" || b.Bindings["subject_epoch"] != "3" {
		t.Fatalf("got %v %v, %v %v; want epoch 3 twice", a.Bindings, errA, b.Bindings, errB)
	}
}

func TestAMissingStoredEpochRefusesTheRequestAndIsNeverOne(t *testing.T) {
	for _, n := range []int{0, -1} {
		if got, err := storedRig(n).call(); !errors.Is(err, request.ErrBinding) || got.ReceiptID != "" {
			t.Errorf("stored epoch %d: got %+v, %v; want ErrBinding and the zero request", n, got, err)
		}
	}
}

func TestAnOutcomeWithNoEpochBindingNeedsNoStoredEpoch(t *testing.T) {
	r := newRig()
	r.rd.facts.Epoch = 0
	if _, err := r.call(); err != nil {
		t.Fatalf("an outcome with no EPOCH binding was refused for a missing epoch: %v", err)
	}
}
