package recorder

// EXP-01 (REQ-AUD-002, REQ-AUD-003, REQ-SEC-004; SoT 38.3): each claim of an answer that states facts names the resource they are about in `disclosed_refs`, in the form the contract has. SYNTHETIC.

import (
	"reflect"
	"testing"

	"github.com/Noemai-org/noema/services/core/explanation"
)

const synRef = "syn.thing:TX4411"

func disclosing(ref string) explanation.Event {
	e := ok("Your transfer of XTA 5,000 has settled.", "f1")
	e.Advice = &explanation.AdviceText{Text: "Synthetic advice.", TemplateID: adviceID}
	e.Discloses = ref
	return e
}

func TestTheClaimsNameTheResourceTheFactsAreAbout(t *testing.T) {
	for name, want := range map[string][]string{synRef: {synRef}, "": {}} {
		ev, err := build(subj, disclosing(name))
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range pl(ev)["claims"].([]any) {
			if got := c.(map[string]any)["disclosed_refs"]; !reflect.DeepEqual(got, want) {
				t.Errorf("%q: disclosed_refs %v, want %v", name, got, want)
			}
		}
	}
}

func TestAReferenceTheReconstructionCouldNotServeIsRefused(t *testing.T) {
	for _, ref := range []string{"TX4411", "syn.thing:", "Syn.thing:TX4411", "syn.thing:TX 4411"} {
		if _, err := build(subj, disclosing(ref)); err == nil {
			t.Errorf("%q was accepted", ref)
		}
	}
}

func TestABlockedExplanationDisclosesNothing(t *testing.T) {
	if _, err := build(subj, explanation.Event{CorrelationID: "corr_c1", Rules: []string{"NO_TEMPLATE"}, Discloses: synRef}); err == nil {
		t.Error("a blocked explanation that names a resource was accepted")
	}
}

// The form with no claim has no place for a reference, so an event that has both is refused and the reference is never lost.
func TestARefusalWithNoClaimNamesNoResource(t *testing.T) {
	e := ok("This service cannot do that.")
	e.RefusalOf = "dec_AA1"
	if _, err := build(subj, e); err != nil {
		t.Fatal(err)
	}
	e.Discloses = synRef
	if _, err := build(subj, e); err == nil {
		t.Error("a refusal with no claim that names a resource was accepted")
	}
}
