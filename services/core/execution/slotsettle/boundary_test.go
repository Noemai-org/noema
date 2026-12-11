package slotsettle_test

// SoT 51, INV-01, INV-38, A1113: Execution settles its own slot and reads Outcome's output as Record events. The package imports neither Outcome nor Trust, and calls none of the functions that are
// Outcome's (a finding, a settle) or the new decision's (a release). The patterns it checks are the contract's.

import (
	"encoding/json"
	"go/ast"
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

// The one slot function Execution calls is effect_slot_advance, and the one place it is called is move, which reads the slot again after the append and goes on only for a DISPATCHED slot, to APPLIED or
// to UNKNOWN. The package has no word for any other source state of a move, no constant that moves a slot into RELEASED, and no call of the Outcome login's settle (A1146 under A985, A944; migrations
// 0049, 0059, 0062). An UNKNOWN slot is moved only by the A985 finding through the table trigger.
func TestTheOnlySlotFunctionCalledIsTheHoldersAdvanceFromDispatched(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	fs := token.NewFileSet()
	fnRe := regexp.MustCompile(`effect_slot_(advance|settle|record|release|reserve)[a-z_]*`)
	callers := map[string]bool{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fs, f, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		src, _ := os.ReadFile(f)
		for _, m := range fnRe.FindAll(src, -1) {
			if string(m) != "effect_slot_advance" {
				t.Errorf("%s names %s: the only slot function the package calls is effect_slot_advance", f, m)
			}
		}
		for _, d := range af.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			calls := false
			ast.Inspect(fd, func(n ast.Node) bool {
				if bl, ok := n.(*ast.BasicLit); ok && strings.Contains(bl.Value, "effect_slot_advance") {
					calls = true
				}
				return true
			})
			if !calls {
				continue
			}
			callers[fd.Name.Name] = true
			guarded := false
			ast.Inspect(fd, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Ident:
					if x.Name == "stateUnknown" || x.Name == "ToUnknown" {
						t.Errorf("%s calls effect_slot_advance and names %s: no advance has an UNKNOWN source", fd.Name.Name, x.Name)
					}
				case *ast.BinaryExpr:
					if l, ok := x.X.(*ast.Ident); ok && l.Name == "state" && x.Op == token.NEQ {
						if r, ok := x.Y.(*ast.Ident); ok && r.Name == "stateDispatched" {
							guarded = true
						}
					}
				}
				return true
			})
			if !guarded {
				t.Errorf("%s calls effect_slot_advance without the guard `state != stateDispatched` on the slot read after the append", fd.Name.Name)
			}
		}
	}
	if len(callers) != 1 || !callers["move"] {
		t.Errorf("effect_slot_advance is called from %v, want the function move alone", callers)
	}
}

// The skip reason that once said "an UNKNOWN slot needs Outcome's settle" is gone, with every word that names it: Execution does not tell Outcome what to do (A1135 as settled by A1146).
func TestTheSkipReasonThatNamedAnOutcomeSettleIsGone(t *testing.T) {
	words := []string{"NEEDS_OUTCOME" + "_SETTLE", "NeedsOutcome" + "Settle"}
	for _, pat := range []string{"*.go", "*.md", filepath.Join("..", "README.md"), filepath.Join("..", "..", "..", "..", "status", "EXE-14.md")} {
		files, _ := filepath.Glob(pat)
		for _, f := range files {
			src, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			for _, w := range words {
				if strings.Contains(string(src), w) {
					t.Errorf("%s still names %s", f, w)
				}
			}
		}
	}
}
