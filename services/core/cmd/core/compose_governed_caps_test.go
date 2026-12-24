package main

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// A1368 (the first stack run that reached the core): governedCaps asks the pack's outcomes for each governed capability, and it must not need a tenant to do so. A request with no tenant
// was refused with "the pack gives no outcome", and the core stopped at configuration. SYNTHETIC pack.
func TestGovernedCapabilitiesAreReadFromTheRealPackWithoutATenant(t *testing.T) {
	dir := psrcCopy(t)
	p, err := packload.Load(dir, psrcManifest, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := trustpack.LoadVerifiedWithLimits(p.Pack, p.ActionGraphs, p.Limits)
	if err != nil {
		t.Fatal(err)
	}
	caps, gap, err := governedCaps(Env{}, func(Env) (*trustpack.Pack, error) { return pk, nil })
	if err != nil || gap {
		t.Fatalf("governed capabilities: gap=%v err=%v", gap, err)
	}
	if len(caps) == 0 {
		t.Fatal("the pack declares governed capabilities and none was read")
	}
	for id, c := range caps {
		if c.ConnectorRef == "" || c.Command == "" || c.SettleWindowSeconds <= 0 {
			t.Fatalf("capability %s: incomplete %+v", id, c)
		}
	}
}
