package main

// EXE-18, NEU-11 (A1987, A2043, A2046; REQ-TRU-010, REQ-TRU-016, REQ-CAP-002, REQ-SEC-004; INV-05, INV-12, INV-14, INV-16): one program over three packs, with no branch for any of them. The first
// pack the core serves, a pack of another industry that hands over in the console and has no case at all, and hostile packs that label a governed write (a correction, a hold) as a handoff. The first two
// load and are routed; the third never loads. packs/tests/test_exe18_three_packs.py is the same program for packcheck. SYNTHETIC: every change is made in memory.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

type threeDoc = map[string]any

// threeConsole makes the pack hand over in the console and nowhere else, as a pack declares it.
func threeConsole(d threeDoc) {
	d["schema_version"] = "3.1"
	delete(d, "channels") // pack.v3; `channels` is pack.v4 (R43)
	d["handoff"] = threeDoc{"steps": []any{}, "destinations": []any{"CONSOLE"}, "destination_has_status": false}
}

// threeWith is the pack's members with its pack file changed.
func threeWith(t *testing.T, members map[string][]byte, change func(threeDoc)) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for name, b := range members {
		out[name] = b
	}
	var d threeDoc
	if err := json.Unmarshal(members["pack"], &d); err != nil {
		t.Fatal(err)
	}
	change(d)
	raw, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	out["pack"] = raw
	return out
}

func threeOther(t *testing.T) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(psrcPacks(), "conformance", "conformance_healthcare.json"))
	if err != nil {
		t.Fatal(err)
	}
	return map[string][]byte{"pack": raw}
}

// threeLoad is the core's load of a tenant's pack: the handoff it declares and the router that serves it, or the first refusal.
func threeLoad(t *testing.T, members map[string][]byte) (*packdoc.Handoff, *packRouter, error) {
	t.Helper()
	h, err := packdoc.HandoffOf(members["pack"])
	if err != nil {
		return nil, nil, err
	}
	r, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"p@1": members})})
	return h, r, err
}

func TestAPackThatHandsOverInTheConsoleLoadsWhetherOrNotItHasACase(t *testing.T) {
	t.Parallel()
	for name, members := range map[string]map[string][]byte{"the first pack": routeFinMembers(t), "another industry, no case": threeOther(t)} {
		t.Run(name, func(t *testing.T) {
			members := threeWith(t, members, threeConsole)
			h, r, err := threeLoad(t, members)
			if err != nil {
				t.Fatal(err)
			}
			if h == nil || !h.Console || h.Connector || len(h.Steps) != 0 || h.DestinationHasStatus {
				t.Fatalf("handoff %+v; want the console alone, with no step", h)
			}
			var doc struct {
				Caps []struct {
					ID         string `json:"capability_id"`
					Prohibited bool   `json:"prohibited"`
				} `json:"capabilities"`
			}
			if err := json.Unmarshal(members["pack"], &doc); err != nil || len(doc.Caps) == 0 {
				t.Fatalf("capabilities: %d, %v", len(doc.Caps), err)
			}
			bound, err := packdoc.AdapterBindings(members["pack"])
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range doc.Caps {
				if rp, err := r.PackOfCapability("ten_aa", c.ID); err != nil || rp.Pack == nil {
					t.Errorf("%s: %v; want its own pack, readable by Trust", c.ID, err)
				}
				if _, err := r.PackOfCapability("ten_bb", c.ID); !errors.Is(err, errPackRouteUnknown) {
					t.Errorf("%s for another tenant: %v; want errPackRouteUnknown", c.ID, err)
				}
				if _, ok := bound[c.ID]; ok && c.Prohibited {
					t.Errorf("%s is prohibited and has an adapter", c.ID)
				}
			}
			if _, err := r.PackOfCapability("ten_aa", "p.cap.not_declared"); !errors.Is(err, errPackRouteUnknown) {
				t.Errorf("an unknown capability: %v; want errPackRouteUnknown", err)
			}
		})
	}
}

// threeLabel makes the handoff of the pack that one capability, under the archetype ("" leaves its binding as it is).
func threeLabel(id, kind string) func(threeDoc) {
	return func(d threeDoc) {
		threeConsole(d)
		h := d["handoff"].(threeDoc)
		h["steps"] = []any{threeDoc{"capability_id": id}}
		if kind == "" {
			return
		}
		if kind == "DELIVER_HANDOFF" {
			h["destinations"] = []any{"CONSOLE", "CONNECTOR"}
		}
		kept := []any{threeDoc{"capability_id": id, "archetype": kind}}
		bound, _ := d["archetype_bindings"].([]any) // the shipped pack binds none
		for _, b := range bound {
			if b.(threeDoc)["archetype"] != kind && b.(threeDoc)["capability_id"] != id {
				kept = append(kept, b)
			}
		}
		d["archetype_bindings"] = kept
	}
}

func TestAPackThatLabelsAGovernedWriteAsAHandoffNeverLoads(t *testing.T) {
	t.Parallel()
	members := routeFinMembers(t)
	_, governed, err := packdoc.DecodeGoverned(members["pack"])
	if err != nil || len(governed) < 2 {
		t.Fatalf("governed writes %v, %v; the suite needs a correction and a hold", governed, err)
	}
	for _, id := range governed {
		for _, kind := range []string{"", "DELIVER_HANDOFF", "APPEND_EVIDENCE", "LOG_REFERENCE"} {
			hostile := threeWith(t, members, threeLabel(id, kind))
			if _, _, err := threeLoad(t, hostile); !errors.Is(err, packdoc.ErrDecode) {
				t.Errorf("%s as %q: %v; want packdoc.ErrDecode", id, kind, err)
			}
			if _, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"p@1": hostile})}); !errors.Is(err, errPackRouteLoad) {
				t.Errorf("%s as %q: the router gave %v; want errPackRouteLoad", id, kind, err)
			}
		}
	}
}
