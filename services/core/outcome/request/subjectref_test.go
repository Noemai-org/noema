package request_test

// LANE-5 (A783, interim, relayed; REQ-VER-001; INV-04, INV-12, INV-14, AGENT-13): the intent's subject is its resolved resource reference, `<vertical>.<kind>:<id>` (common.v1
// ResourceRef). The EPOCH read is given that whole reference and the principal the grant was issued to (the case list is read in that scope), and the SUBJECT source binds the id the
// case system is read by (the verifier's transaction reference), never the reference with its kind. A subject that is not a resource reference is refused (ErrBinding) before anything
// is read. All data is SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/outcome/request"
)

const subjectRef = "fin.transaction:" + subject // subject is the id, "TX1"

func refRig(ep *epochsFake, ref string) *rig {
	r := epochRig()
	r.rd.facts.Subject = ref
	return r
}

func TestTheEpochReadGetsTheWholeReferenceAndThePrincipalAndSubjectBindsTheID(t *testing.T) {
	ep := &epochsFake{n: 4}
	b, err := refRig(ep, subjectRef).callWith(ep)
	if err != nil {
		t.Fatalf("a valid resource reference was refused: %v", err)
	}
	if b["subject_ref"] != subject || b["logical_resolution_epoch"] != "4" {
		t.Errorf("bindings %v; want subject_ref %q (the id) and the epoch 4", b, subject)
	}
	if ep.calls != 1 || ep.tenant != tenant || ep.principal != princ || ep.subj != subjectRef {
		t.Errorf("epoch port called %d times for (%q, %q, %q); want once for (%q, %q, %q)", ep.calls, ep.tenant, ep.principal, ep.subj, tenant, princ, subjectRef)
	}
}

func TestBuildTakesTheIDOfTheReferenceForTheSubjectSource(t *testing.T) {
	in := withSubjectAndEpoch()
	in.Subject = subjectRef
	r := build(t, in)
	if r.Bindings["subject_ref"] != subject {
		t.Errorf("subject_ref %q; want the id %q", r.Bindings["subject_ref"], subject)
	}
}

func TestASubjectThatIsNotAResourceReferenceIsRefusedAndNothingIsRead(t *testing.T) {
	for _, bad := range []string{subject, "fin.transaction:", ":TX1", "fin.transaction:a:b", "Fin.transaction:TX1", "fin:TX1", "fin.transaction:" + string(make([]byte, 65)), "fin.transaction:TX 1"} {
		ep := &epochsFake{n: 4}
		if b, err := refRig(ep, bad).callWith(ep); !errors.Is(err, request.ErrBinding) || len(b) != 0 || ep.calls != 0 {
			t.Errorf("subject %q: bindings %v, error %v, port calls %d; want ErrBinding, no request and no read", bad, b, err, ep.calls)
		}
		in := withSubjectAndEpoch()
		in.Subject = bad
		if _, err := request.Build(in); !errors.Is(err, request.ErrBinding) {
			t.Errorf("Build with subject %q: error %v; want ErrBinding", bad, err)
		}
	}
}
