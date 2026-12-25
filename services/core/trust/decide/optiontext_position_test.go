package decide_test

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/decide"
)

// REQ-AMB-005, INV-06: a bare number the list is long enough for may be a place in it ("2", the second), so alone it names no candidate: the one it names by a date can be another. With a word that says
// what it is, or when no place in the list has it, it is what the label says. SYNTHETIC.
func TestAMB03ABareNumberThatCouldBeAPlaceInTheListNamesNothing(t *testing.T) {
	offered := []decide.Described{
		{ID: "cand_first", Labels: []string{"5,000 to account ending 1746, 2 Dec 2026, 10:20", "2 Dec 2026, 10:20"}},
		{ID: "cand_second", Labels: []string{"5,000 to account ending 1030, 1 Dec 2026, 09:15", "1 Dec 2026, 09:15"}},
		{ID: "cand_third", Labels: []string{"5,000 to account ending 2210, 17 Nov 2026, 09:15", "17 Nov 2026, 09:15"}},
	}
	filler := []string{"the", "one"}
	for _, said := range []string{"2", "the 2 one", "1", "02", "2 2", "1.", "the one"} {
		if got, ok := decide.MatchDescribed(said, offered, filler); ok {
			t.Errorf("%q chose %s", said, got)
		}
	}
	for said, want := range map[string]string{"2 Dec": "cand_first", "the 1 Dec one": "cand_second", "17": "cand_third", "1746": "cand_first", "10:20": "cand_first"} {
		if got, ok := decide.MatchDescribed(said, offered, filler); !ok || got != want {
			t.Errorf("%q chose %q, %v; want %s", said, got, ok, want)
		}
	}
}
