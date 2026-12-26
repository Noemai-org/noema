package decide_test

// AMB-03 (REQ-AMB-005): OptionLabel gives exactly the label the question gave a candidate, in both modes.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

func TestAMB03TheLabelOfACandidateIsTheOneTheQuestionGaveIt(t *testing.T) {
	order := []decide.AttributeSpec{{Name: "day", LabelTemplate: "on {value}"}, {Name: "shop", LabelTemplate: "at {value}"}}
	c := decide.Candidate{ID: "c1", Display: "10 on Monday", Attrs: map[string]string{"day": "Monday"}}
	for name, w := range map[string]struct {
		c         decide.Candidate
		attribute string
		want      string
		ok        bool
	}{
		"options": {c, "", "10 on Monday", true}, "attribute": {c, "day", "on Monday", true},
		"no display": {decide.Candidate{ID: "c1"}, "", "", false}, "no value": {c, "shop", "", false}, "unknown attribute": {c, "colour", "", false},
	} {
		if got, ok := decide.OptionLabel(w.c, w.attribute, order); ok != w.ok || (ok && got != w.want) {
			t.Errorf("%s: %q %v; want %q %v", name, got, ok, w.want, w.ok)
		}
	}
}
