package trustport

// PCK-07 (A1049; INV-14): the values a closed field of a candidate may take are the pack's. SYNTHETIC data.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields/fieldstest"
)

func TestACandidateIsHeldToThePacksValues(t *testing.T) {
	c := fieldstest.V3(contracts.CandidatesResponseV2Candidate{Currency: "XTS", Direction: "OUTGOING"})
	for name, tc := range map[string]struct {
		permitted map[string][]string
		want      bool
	}{
		"inside every set":   {map[string][]string{"currency": {"XTS"}, "direction": {"OUTGOING", "INCOMING"}}, true},
		"outside one set":    {map[string][]string{"currency": {"XTS"}, "direction": {"INCOMING"}}, false},
		"a field it has not": {map[string][]string{"colour": {"red"}}, false},
		"nothing declared":   {nil, false},
	} {
		if got := candPermitted(c, tc.permitted); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
