package standin

import "testing"

// A1248 (G1): the candidate search's counterparty filter narrows by the words the caller names, not by the whole stored value: a customer says "Chidi" of a payee stored as "Chidi Okonkwo"
// (the core's matcher scores the stored name; an exact filter at the source made every such search empty).
func TestTheCounterpartyFilterIsAWordMatchOnTheStoredName(t *testing.T) {
	for filter, want := range map[string]bool{"Chidi": true, "chidi okonkwo": true, "OKONKWO chidi": true, "Chid": false, "Amina": false, "ben_0001": false} {
		if got := hasAllWords("Chidi Okonkwo", filter); got != want {
			t.Fatalf("%q: want %v, got %v", filter, want, got)
		}
	}
	if !hasAllWords("ben_0001", "ben_0001") || hasAllWords("ben_0001", "ben_9999") {
		t.Fatal("a stored id is still matched by its own words")
	}
}
