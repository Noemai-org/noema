package slotsettle_test

// SoT 51, INV-01, INV-38, A1113: Execution settles its own slot and reads Outcome's output as Record events. The package imports neither Outcome nor Trust, and calls none of the functions that are
// Outcome's (a finding, a settle) or the new decision's (a release). The patterns it checks are the contract's.

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/slotsettle"
)

func TestThePackageImportsNeitherOutcomeNorTrust(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fs := token.NewFileSet()
	for _, f := range files {
		af, err := parser.ParseFile(fs, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, im := range af.Imports {
			p := strings.Trim(im.Path.Value, `"`)
			for _, banned := range []string{"/services/core/outcome", "/services/core/trust", "/services/core/adapters"} {
				if strings.Contains(p, banned) {
					t.Errorf("%s imports %s", f, p)
				}
			}
		}
	}
}

func TestThePackageCallsNoFunctionOfOutcomeOrOfARelease(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	re := regexp.MustCompile(`effect_slot_(settle|record|release|reserve)`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := re.Find(src); m != nil {
			t.Errorf("%s names %s: Execution settles with the holder advance only (A985, A944)", f, m)
		}
	}
}

func TestThePatternsAreTheContractsPatterns(t *testing.T) {
	want := map[string][2]string{"GrantId": {"common.v1.json", "GrantId"}, "PackId": {"common.v1.json", "PackId"}, "Id": {"common.v1.json", "Id"}, "SlotKey": {"common.v2.json", "SlotKey"}}
	got := slotsettle.Patterns()
	if len(got) != len(want) {
		t.Fatalf("%d patterns, want %d", len(got), len(want))
	}
	for name, loc := range want {
		data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", loc[0]))
		if err != nil {
			t.Fatal(err)
		}
		var doc struct {
			Defs map[string]struct {
				Pattern string `json:"pattern"`
			} `json:"$defs"`
		}
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if p := doc.Defs[loc[1]].Pattern; p == "" || p != got[name] {
			t.Errorf("pattern of %s is %q, the contract's is %q", name, got[name], p)
		}
	}
}

// The payloads are the closed objects of record-event.v4 minor 4.4: the Go types the package writes are generated from them, and these are their members.
func TestThePayloadsAreTheClosedObjectsOfMinor44(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "contracts", "schemas", "record-event.v4.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs map[string]struct {
			Properties map[string]json.RawMessage `json:"properties"`
			Additional bool                       `json:"additionalProperties"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	for def, n := range map[string]int{"EffectSlotAppliedPayload": 5, "EffectSlotUnknownPayload": 4} {
		d := doc.Defs[def]
		if len(d.Properties) != n || d.Additional {
			t.Errorf("%s has %d members (closed %v), want %d closed", def, len(d.Properties), !d.Additional, n)
		}
	}
}
