package main

// EXE-18 (A2040, A2046; REQ-TRU-016, REQ-TRU-010; INV-16): a pack that declares a handoff is of minor 3.1 of pack.v3 (AGENT-15). Trust must read it as it read minor 3.0; a router that knew 3.0 alone
// routed it with no trustpack.Pack, and every decision of its tenant was refused. SYNTHETIC: the changes are made in memory.

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// routeFirstAt is the first pack's verified members with its pack file at that schema_version, handing over in the console when the minor allows it.
func routeFirstAt(t *testing.T, version string, console bool) map[string][]byte {
	t.Helper()
	members := routeFinMembers(t)
	var doc map[string]any
	if err := json.Unmarshal(members["pack"], &doc); err != nil {
		t.Fatal(err)
	}
	doc["schema_version"] = version
	delete(doc, "channels") // these versions are pack.v3; `channels` is pack.v4 (R43)
	delete(doc, "handoff")
	if console {
		doc["handoff"] = map[string]any{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": false}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	members["pack"] = raw
	return members
}

func TestAPackOfEitherMinorOfVersion3IsRoutedWithItsTrustPack(t *testing.T) {
	for name, members := range map[string]map[string][]byte{
		"minor 3.0": routeFirstAt(t, "3.0", false), "minor 3.1, no handoff": routeFirstAt(t, "3.1", false), "minor 3.1, a console handoff": routeFirstAt(t, "3.1", true),
	} {
		r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{routeFinRef: members})})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		route, err := r.PackOfNode("ten_aa", routeFinNode)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if p, err := route.TrustPack(); err != nil || p == nil {
			t.Errorf("%s: %v; Trust would refuse every decision of the tenant", name, err)
		}
	}
}

// A minor the core does not know stops the router: it is not routed as a pack that merely has no trustpack.Pack.
func TestAPackOfAnUnknownMinorStopsTheRouter(t *testing.T) {
	for _, version := range []string{"3.9", "3.10", "3.1.1", "3.", "3"} {
		_, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{routeFinRef: routeFirstAt(t, version, false)})})
		if !errors.Is(err, errPackRouteLoad) {
			t.Errorf("version %q: got %v, want errPackRouteLoad", version, err)
		}
	}
}

func TestAPackOfVersion1IsStillRoutedWithItsTrustPack(t *testing.T) {
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"p@1": threeOther(t)})})
	if err != nil {
		t.Fatal(err)
	}
	for id := range r.tenants["ten_aa"].caps {
		if rp, err := r.PackOfCapability("ten_aa", id); err != nil || rp.Pack == nil {
			t.Fatalf("%s: %v; want a trustpack.Pack", id, err)
		}
		return
	}
	t.Fatal("the pack declares no capability")
}
