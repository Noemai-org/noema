package neutralpack_test

import (
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/neutralpack"
)

func TestFixtureLoadsAndIsNeutral(t *testing.T) {
	p, err := neutralpack.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Archetypes) != 4 || len(p.Capabilities) != 4 || len(p.SourceRecords) == 0 {
		t.Fatalf("fixture shape: %+v", p)
	}
}

// Negative test: a planted industry term, country term, currency code or pack-namespaced id must fail the scan.
func TestPlantedTermFailsTheScan(t *testing.T) {
	raw, err := neutralpack.Raw()
	if err != nil {
		t.Fatal(err)
	}
	for _, planted := range []string{"payment", "NGN", "ledger", "Nigeria", "fin.cap.x", "fintech"} {
		doc := strings.Replace(string(raw), "party_1", "party_1 "+planted, 1)
		bad, err := neutralpack.Scan([]byte(doc))
		if err != nil || len(bad) == 0 {
			t.Errorf("planted %q was not found (err=%v)", planted, err)
		}
	}
	if bad, _ := neutralpack.Scan(raw); len(bad) != 0 {
		t.Errorf("the unmodified fixture must scan clean, found %v", bad)
	}
}
