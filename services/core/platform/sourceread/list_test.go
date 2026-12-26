package sourceread_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// REQ-CTX-001, INV-19: a list is never asked for without its source, its kind and its subject, which a connector could answer with somebody else's records.
func TestAListRequestNamesItsSourceItsKindAndItsSubject(t *testing.T) {
	target := sourceread.Target{Source: "acme.src.things", ResourceKind: "acme.thing"}
	for name, r := range map[string]sourceread.ListRequest{
		"nothing":    {},
		"no source":  {Target: sourceread.Target{ResourceKind: "acme.thing"}, SubjectRef: "acme.job:T1"},
		"no kind":    {Target: sourceread.Target{Source: "acme.src.things"}, SubjectRef: "acme.job:T1"},
		"no subject": {Target: target},
	} {
		if re := sourceread.ErrorOf(r.Validate()); re == nil || re.Failure != sourceread.FailureInvalid {
			t.Errorf("%s: %v; want INVALID", name, r.Validate())
		}
	}
	for _, subject := range []string{"acme.job:T1", "T1"} { // a pack subject, and the id of a record of another list
		if err := (sourceread.ListRequest{Target: target, SubjectRef: subject}).Validate(); err != nil {
			t.Errorf("a whole request about %s: %v", subject, err)
		}
	}
}
