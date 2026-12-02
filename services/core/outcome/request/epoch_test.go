package request_test

// STM-01, A740 and A776, then A798 (interim; REQ-VER-001, REQ-OUT-001; INV-04, INV-12, INV-19, INV-21): the EPOCH source of an outcome binding. The pack names a variable whose value is the
// logical-resolution epoch; the request builder binds the epoch it is given and refuses when none was given: a missing epoch is never 1 (INV-19). Since A798 GrantRequests gives it the epoch
// stored with the decision's intent (Facts.Epoch, epoch_stored_test.go), not a live read through a port; the port and its tests are gone. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
)

func withEpochBinding(in request.Inputs) request.Inputs {
	b := map[string]request.Source{}
	for k, v := range in.Bindings {
		b[k] = v
	}
	b["subject_epoch"] = request.Source{Kind: request.FromEpoch}
	in.Bindings = b
	return in
}

func intp(n int) *int { return &n }

func TestTheBuilderBindsTheEpochItIsGiven(t *testing.T) {
	in := withEpochBinding(good())
	in.Epoch = intp(3)
	if got := build(t, in).Bindings["subject_epoch"]; got != "3" {
		t.Errorf("subject_epoch = %q, want 3", got)
	}
}

func TestAnEpochBindingWithNoEpochOrANonPositiveOneOrAName_IsRefused(t *testing.T) {
	for name, mutate := range map[string]func(*request.Inputs){
		"no epoch read":  func(in *request.Inputs) { in.Epoch = nil },
		"epoch zero":     func(in *request.Inputs) { in.Epoch = intp(0) },
		"epoch negative": func(in *request.Inputs) { in.Epoch = intp(-2) },
		"a name on an epoch source": func(in *request.Inputs) {
			in.Epoch = intp(2)
			in.Bindings["subject_epoch"] = request.Source{Kind: request.FromEpoch, Name: "transaction_ref"}
		},
	} {
		in := withEpochBinding(good())
		mutate(&in)
		if _, err := request.Build(in); !errors.Is(err, request.ErrBinding) {
			t.Errorf("%s: err %v, want ErrBinding", name, err)
		}
	}
}

func TestAnEpochIsNotBoundForABindingThatIsNotAnEpoch(t *testing.T) {
	in := good()
	in.Epoch = intp(9)
	for k, v := range build(t, in).Bindings {
		if v == "9" {
			t.Errorf("binding %s took the epoch", k)
		}
	}
}
