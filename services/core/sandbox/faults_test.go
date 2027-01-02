package sandbox

import "testing"

// SBX-02 (design v3.2 section 10). Faults come from the suite Noema is tested with, never from mocks.
func TestTheFaultCatalogueMatchesThePortalFile(t *testing.T) {
	var f struct {
		Faults []struct {
			ID        string  `json:"id"`
			Kind      string  `json:"kind"`
			Producer  string  `json:"producer"`
			Ref       *string `json:"ref"`
			Available bool    `json:"available"`
		} `json:"faults"`
	}
	portalFile(t, "faults.json", &f)
	got := Faults()
	if len(got) != len(f.Faults) || len(got) != 10 {
		t.Fatalf("want ten faults, got %d (portal %d)", len(got), len(f.Faults))
	}
	for i, p := range f.Faults {
		g := got[i]
		if g.ID != p.ID || g.Kind != p.Kind || string(g.Producer) != p.Producer || g.Available() != p.Available {
			t.Fatalf("fault %s differs: %+v vs %+v", p.ID, g, p)
		}
	}
}

func TestAFaultWithNoProducerIsUnavailableAndHasNoReference(t *testing.T) {
	for _, f := range Faults() {
		if f.Producer == ProducerNone && (f.Available() || f.Ref != "") {
			t.Fatalf("%s: no producer means unavailable and no reference", f.ID)
		}
		if f.Producer != ProducerNone && f.Ref == "" {
			t.Fatalf("%s: a producer needs a reference to the plan effect or hostile mode", f.ID)
		}
	}
}

func TestLookupOfAnUnknownFaultFailsClosed(t *testing.T) {
	if _, err := FaultByID("nope"); err == nil {
		t.Fatal("an unknown fault must be an error")
	}
	if f, err := FaultByID("lagging_reads"); err != nil || f.Ref != "DELAYED_FINALITY" {
		t.Fatalf("lagging_reads: %+v %v", f, err)
	}
}
