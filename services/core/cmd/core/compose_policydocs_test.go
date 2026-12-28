package main

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/record/reconstruct"
	"github.com/Noemai-org/noema/services/core/trust/policy"
)

// PCK-06 (A1958; REQ-AUD-003): what the core holds for the reconstruction is each loaded pack's policy version, the hash a publication of it carries, and the control references of its rules.
func TestThePolicyDocumentsOfTheLoadedPacksCarryTheirPublishedHashAndTheirReferences(t *testing.T) {
	doc := `{"policy_id":"test.pol","version":"3.1","rules":[{"rule_id":"test.pol.a","control_refs":["CTRL-7"]},{"rule_id":"test.pol.b"}]}`
	want, err := policy.DocumentHash([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	got, err := policyDocuments([][]byte{[]byte(`{"policy":` + doc + `}`), []byte(`{"policy":{"policy_id":"test.other","version":"1.0","rules":[{"rule_id":"test.other.a"}]}}`)})
	if err != nil || len(got) != 1 {
		t.Fatalf("documents %+v, %v; want the one whose rules carry a reference", got, err)
	}
	if d := got[0]; d.PolicyID != "test.pol" || d.Version != "3.1" || d.DocumentHash != want || !reflect.DeepEqual(d.ControlRefs, map[string][]string{"test.pol.a": {"CTRL-7"}}) {
		t.Errorf("document %+v; want test.pol 3.1 with hash %s and the reference of rule a alone", d, want)
	}
}

func TestAPackWhosePolicyHasNoSingleReadingHasNoDocumentToShow(t *testing.T) {
	for _, raw := range []string{`{"policy":{"policy_id":"p.q","policy_id":"p.r","version":"1.0","rules":[{"rule_id":"p.q.a","control_refs":["X"]}]}}`, `{`, `{"policy":[]}`} {
		if got, err := policyDocuments([][]byte{json.RawMessage(raw)}); err == nil {
			t.Errorf("%s: %+v; want an error", raw, got)
		}
	}
}

func TestTheReconstructionRouteIsGivenTheHeldPolicyDocuments(t *testing.T) {
	docs := []reconstruct.PolicyDocument{{PolicyID: "test.pol", Version: "3.1"}}
	for _, r := range apiRoutes(Components{Records: noRecords{}, PolicyDocuments: docs}, nil) {
		if h, ok := r.Handler.(*reconstruct.Handler); ok && reflect.DeepEqual(h.Policies, docs) {
			return
		}
	}
	t.Error("no route serves a reconstruction with the held policy documents")
}

type noRecords struct{}

func (noRecords) For(string) (reconstruct.TxBeginner, error) { return nil, nil }
