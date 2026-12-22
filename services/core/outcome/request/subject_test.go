package request_test

// A783 and A785 (interim, relayed; REQ-VER-001, REQ-OUT-001; INV-04, INV-12, INV-14, INV-19): the SUBJECT source of an outcome binding. The pack's `subject_resource: SUBJECT` takes the
// intent's resolved subject as its reference `<vertical>.<kind>:<id>`, supplied by the reader. A785: the NextEpoch port is asked about the WHOLE reference (it refuses anything else),
// while the request's subject variable and transaction reference, which the verifier looks cases up by, are the ID PART of it, split by the contract's one parser
// (resourceref.Parse). The core holds no vertical or kind word. A subject the reader did not find, or that is not a reference, is ErrBinding and nothing is read. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
)

const (
	subjectRef = "syn.thing:TX1" // the whole reference: what the bridge sends, the case system stores and the verifier looks cases up by (A1313)
)

func withSubjectBinding(in request.Inputs) request.Inputs {
	b := map[string]request.Source{}
	for k, v := range in.Bindings {
		b[k] = v
	}
	b["subject_resource"] = request.Source{Kind: request.FromSubject}
	in.Bindings = b
	in.Subject = subjectRef
	return in
}

// A785, A1313: the variable and the transaction reference are the whole reference the subject is, once it has parsed as one.
func TestTheBuilderBindsTheWholeSubjectReferenceItIsGiven(t *testing.T) {
	r := build(t, withSubjectBinding(good()))
	if r.Bindings["subject_resource"] != subjectRef || r.TransactionRef != subjectRef {
		t.Errorf("subject_resource = %q, transaction ref = %q; want the whole reference %q for both", r.Bindings["subject_resource"], r.TransactionRef, subjectRef)
	}
}

func TestASubjectThatIsNotAReferenceOrASourceWithANameIsRefused(t *testing.T) {
	for name, subj := range map[string]string{
		"empty":             "",
		"a bare id":         "TX1",
		"no vertical":       "thing:TX1",
		"no kind":           "syn.:TX1",
		"empty vertical":    ".thing:TX1",
		"no id":             "syn.thing:",
		"a second colon":    "syn.thing:a:b",
		"a space":           "syn.thing:TX 1",
		"a control":         "syn.thing:TX\x001",
		"no colon":          "syn.thing.TX1",
		"colon first":       ":TX1",
		"a dotted id alone": "TX.1",
	} {
		in := withSubjectBinding(good())
		in.Subject = subj
		if _, err := request.Build(in); !errors.Is(err, request.ErrBinding) {
			t.Errorf("%s: error %v; want ErrBinding", name, err)
		}
	}
	in := withSubjectBinding(good())
	in.Bindings["subject_resource"] = request.Source{Kind: request.FromSubject, Name: "transaction_ref"}
	if _, err := request.Build(in); !errors.Is(err, request.ErrBinding) {
		t.Errorf("a name on a SUBJECT source: error %v; want ErrBinding", err)
	}
}

func subjectRig(epoch int) *rig {
	r := storedRig(epoch)
	r.oc.out.Bindings["subject_resource"] = request.Source{Kind: request.FromSubject}
	r.rd.facts.Subject = subjectRef
	return r
}

// A785 and A798: the id part of the reference is the request's subject, and the epoch is the one stored with the intent (Facts.Epoch); no port is asked for either.
func TestAGrantWhoseSubjectIsBoundFromTheIntentGivesTheRequestTheWholeReferenceAndTheStoredEpoch(t *testing.T) {
	got, err := subjectRig(4).call()
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	if got.Bindings["subject_resource"] != subjectRef || got.Bindings["subject_epoch"] != "4" || got.TransactionRef != subjectRef {
		t.Errorf("bindings %v, transaction ref %q; want the whole reference %q and epoch 4", got.Bindings, got.TransactionRef, subjectRef)
	}
}

func TestAGrantWhoseReaderFoundNoSubjectIsRefusedBeforeAnyBinding(t *testing.T) {
	for name, subj := range map[string]string{"none": "", "a bare id": "TX1"} {
		r := subjectRig(4)
		r.rd.facts.Subject = subj
		if _, err := r.call(); !errors.Is(err, request.ErrBinding) {
			t.Errorf("%s: error %v; want ErrBinding", name, err)
		}
	}
}

func TestSubjectOfIsTheReferenceAnEpochReadIsAskedAbout(t *testing.T) {
	got, err := request.SubjectOf(withSubjectBinding(good()))
	if err != nil || got != subjectRef {
		t.Errorf("SubjectOf = %q, %v; want %q", got, err, subjectRef)
	}
}
