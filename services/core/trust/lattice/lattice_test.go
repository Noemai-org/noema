package lattice_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/lattice"
)

// TRU-16 (N1; REQ-TRU-013, INV-14, INV-32; SYNTHETIC): Trust decides only on the nine core states of the effect lattice. A pack maps its own classifications onto them and declares, per classification,
// `terminal`, `freezes_target` and `finality` (IRREVOCABLE, REVOCABLE_WITHIN(window) or UNDECLARED). The core names no pack classification, and a classification with no mapping is INSUFFICIENT_EVIDENCE with
// finality UNDECLARED (fail closed). Elapsed time never gives finality.

const table = `{"classifications":[
 {"classification":"pack_posted","state":"EFFECT_CONFIRMED","terminal":true,"freezes_target":false,"finality":{"kind":"IRREVOCABLE"}},
 {"classification":"pack_reversible","state":"EFFECT_CONFIRMED","terminal":false,"freezes_target":false,"finality":{"kind":"REVOCABLE_WITHIN","window_seconds":86400}},
 {"classification":"pack_in_doubt","state":"CONTRADICTORY","terminal":false,"freezes_target":true,"finality":{"kind":"UNDECLARED"}}
]}`

func TestTheNineCoreStatesAreExactlyThoseOfTheRequirement(t *testing.T) {
	want := []string{"EFFECT_CONFIRMED", "EFFECT_ABSENT_CONFIRMED", "EFFECT_PENDING", "EFFECT_UNKNOWN", "CORRECTION_CONFIRMED", "CORRECTION_PENDING", "CONTRADICTORY", "ORDER_UNCERTAIN", "INSUFFICIENT_EVIDENCE"}
	var got []string
	for _, s := range lattice.States() {
		got = append(got, string(s))
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("%v", got)
	}
}

func TestAPackClassificationIsMappedOntoTheCoreStateItDeclares(t *testing.T) {
	tab, err := lattice.Load([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	d := tab.Lookup("pack_posted")
	if d.State != lattice.EffectConfirmed || !d.Terminal || d.FreezesTarget || d.Finality.Kind != lattice.Irrevocable || d.Finality.WindowSeconds != 0 {
		t.Fatalf("%+v", d)
	}
	d = tab.Lookup("pack_reversible")
	if d.State != lattice.EffectConfirmed || d.Terminal || d.Finality.Kind != lattice.RevocableWithin || d.Finality.WindowSeconds != 86400 {
		t.Fatalf("%+v", d)
	}
	d = tab.Lookup("pack_in_doubt")
	if d.State != lattice.Contradictory || !d.FreezesTarget || d.Finality.Kind != lattice.Undeclared {
		t.Fatalf("%+v", d)
	}
}

func TestAClassificationWithNoMappingIsInsufficientEvidenceAndUndeclared(t *testing.T) {
	tab, err := lattice.Load([]byte(table))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", "nothing", "PACK_POSTED", "pack_posted "} {
		d := tab.Lookup(name)
		if d.State != lattice.InsufficientEvidence || d.Terminal || d.FreezesTarget || d.Finality.Kind != lattice.Undeclared {
			t.Fatalf("%q: %+v", name, d)
		}
	}
	var zero lattice.Table
	if d := zero.Lookup("pack_posted"); d.State != lattice.InsufficientEvidence || d.Finality.Kind != lattice.Undeclared {
		t.Fatalf("the zero table maps nothing: %+v", d)
	}
}

func TestOnlyAnIrrevocableDeclarationIsFinal(t *testing.T) {
	tab, _ := lattice.Load([]byte(table))
	for name, want := range map[string]bool{"pack_posted": true, "pack_reversible": false, "pack_in_doubt": false, "unmapped": false} {
		if got := tab.Lookup(name).Final(); got != want {
			t.Errorf("%s: Final() = %v, want %v (elapsed time is never finality: there is no clock in this package)", name, got, want)
		}
	}
}

func TestATableThatIsNotExactlyRightIsRefusedWhole(t *testing.T) {
	row := func(extra string) string {
		return `{"classifications":[{"classification":"a","state":"EFFECT_CONFIRMED","terminal":true,"freezes_target":false,"finality":{"kind":"IRREVOCABLE"}` + extra + `}]}`
	}
	bad := map[string]string{
		"unknown state":                     strings.Replace(row(""), "EFFECT_CONFIRMED", "POSTED", 1),
		"a member that is not defined":      row(`,"note":"x"`),
		"state in lower case":               strings.Replace(row(""), "EFFECT_CONFIRMED", "effect_confirmed", 1),
		"no classification name":            strings.Replace(row(""), `"classification":"a"`, `"classification":""`, 1),
		"duplicate classification":          `{"classifications":[{"classification":"a","state":"EFFECT_CONFIRMED","terminal":true,"freezes_target":false,"finality":{"kind":"IRREVOCABLE"}},{"classification":"a","state":"EFFECT_PENDING","terminal":false,"freezes_target":false,"finality":{"kind":"UNDECLARED"}}]}`,
		"a revocable window of zero":        strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"REVOCABLE_WITHIN","window_seconds":0}`, 1),
		"a revocable window missing":        strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"REVOCABLE_WITHIN"}`, 1),
		"a negative window":                 strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"REVOCABLE_WITHIN","window_seconds":-1}`, 1),
		"a window beyond 2^53-1":            strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"REVOCABLE_WITHIN","window_seconds":9007199254740992}`, 1),
		"a fractional window":               strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"REVOCABLE_WITHIN","window_seconds":1.5}`, 1),
		"a window on an irrevocable":        strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"IRREVOCABLE","window_seconds":5}`, 1),
		"a window on an undeclared":         strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"kind":"UNDECLARED","window_seconds":5}`, 1),
		"an unknown finality kind":          strings.Replace(row(""), "IRREVOCABLE", "FINAL", 1),
		"no finality":                       strings.Replace(row(""), `,"finality":{"kind":"IRREVOCABLE"}`, "", 1),
		"terminal not a boolean":            strings.Replace(row(""), `"terminal":true`, `"terminal":"yes"`, 1),
		"terminal missing":                  strings.Replace(row(""), `"terminal":true,`, "", 1),
		"freezes_target missing":            strings.Replace(row(""), `"freezes_target":false,`, "", 1),
		"null":                              `null`,
		"no list":                           `{}`,
		"an empty list":                     `{"classifications":[]}`,
		"a null list":                       `{"classifications":null}`,
		"trailing data":                     row("") + ` {}`,
		"a duplicate member":                strings.Replace(row(""), `"terminal":true`, `"terminal":true,"terminal":false`, 1),
		"a member repeated in another case": strings.Replace(row(""), `"state":"EFFECT_CONFIRMED"`, `"state":"EFFECT_PENDING","State":"EFFECT_CONFIRMED"`, 1),
		"a member only in another case":     strings.Replace(row(""), `"terminal":true`, `"Terminal":true`, 1),
		"a nested member in another case":   strings.Replace(row(""), `{"kind":"IRREVOCABLE"}`, `{"Kind":"IRREVOCABLE"}`, 1),
		"not JSON":                          `classifications`,
		"empty":                             ``,
	}
	for name, doc := range bad {
		t.Run(name, func(t *testing.T) {
			tab, err := lattice.Load([]byte(doc))
			if err == nil || !errors.Is(err, lattice.ErrTable) {
				t.Fatalf("accepted, or the wrong error: %v", err)
			}
			if d := tab.Lookup("a"); d.State != lattice.InsufficientEvidence {
				t.Fatalf("a refused table must map nothing: %+v", d)
			}
		})
	}
}

// INV-14, REQ-TRU-013: the core carries no domain classification name. Every upper-case string literal in this package's non-test source is one of the nine states, the three finality kinds or the three finality statements of A1353.
func TestNoSourceFileNamesAClassificationOfAPack(t *testing.T) {
	allowed := map[string]bool{"UNDECLARED": true, "IRREVOCABLE": true, "REVOCABLE_WITHIN": true, "REVOCABLE": true} // REVOCABLE: the third value a sealed original may state about its finality (A1353)
	for _, s := range []string{"EFFECT_CONFIRMED", "EFFECT_ABSENT_CONFIRMED", "EFFECT_PENDING", "EFFECT_UNKNOWN", "CORRECTION_CONFIRMED", "CORRECTION_PENDING", "CONTRADICTORY", "ORDER_UNCERTAIN", "INSUFFICIENT_EVIDENCE"} {
		allowed[s] = true
	}
	upper := regexp.MustCompile(`^[A-Z][A-Z0-9_]{2,}$`)
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var stray []string
	for _, pkg := range pkgs {
		for _, f := range pkg.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil && upper.MatchString(s) && !allowed[s] {
						stray = append(stray, s)
					}
				}
				return true
			})
		}
	}
	sort.Strings(stray)
	if len(stray) != 0 {
		t.Fatalf("the package names something that is not a core state or a finality kind: %v", stray)
	}
}

// The ceiling is the contract's 2^53-1 and it is inclusive: the largest window is accepted, one more is refused, and a number with leading digits that only look short is not mistaken for a small one.
func TestTheLargestWindowTheContractCarriesIsAcceptedAndOneMoreIsNot(t *testing.T) {
	doc := func(w string) []byte {
		return []byte(`{"classifications":[{"classification":"a","state":"EFFECT_CONFIRMED","terminal":true,"freezes_target":false,"finality":{"kind":"REVOCABLE_WITHIN","window_seconds":` + w + `}}]}`)
	}
	tb, err := lattice.Load(doc("9007199254740991"))
	if err != nil || tb.Lookup("a").Finality.WindowSeconds != 9007199254740991 {
		t.Fatalf("Load of 2^53-1 = %+v, %v; want accepted", tb.Lookup("a"), err)
	}
	for _, w := range []string{"9007199254740992", "10000000000000000", "99999999999999999999"} {
		if _, err := lattice.Load(doc(w)); err == nil {
			t.Fatalf("a window of %s was accepted", w)
		}
	}
}

// A1338 (INV-14): the table's `original` may name the fields that hold the original write's key, correlation, capability and target reference; all four or none, and each a member name.
func TestTheOriginalNamesItsWriteWholeOrNotAtAll(t *testing.T) {
	const head = `{"classifications":[{"classification":"c","state":"EFFECT_CONFIRMED","terminal":true,"freezes_target":false,"finality":{"kind":"IRREVOCABLE"}}],"original":{"source":"s.src","list":"entries","where":[{"field":"kind","equals":"X"}],"field":"amt"`
	for _, c := range []struct {
		name, watch string
		ok, has     bool
	}{
		{"none", ``, true, false},
		{"whole", `,"watch":{"key":"k","correlation":"c","capability":"p","target":"t"}`, true, true},
		{"one missing", `,"watch":{"key":"k","correlation":"c","capability":"p"}`, false, false},
		{"an unknown member", `,"watch":{"key":"k","correlation":"c","capability":"p","target":"t","extra":"x"}`, false, false},
		{"a bad name", `,"watch":{"key":"K","correlation":"c","capability":"p","target":"t"}`, false, false},
	} {
		tb, err := lattice.Load([]byte(head + c.watch + `}}`))
		if (err == nil) != c.ok {
			t.Errorf("%s: error %v", c.name, err)
			continue
		}
		if c.ok {
			o, _ := tb.Original()
			if (o.Watch != nil) != c.has || (c.has && *o.Watch != lattice.WatchFields{Key: "k", Correlation: "c", Capability: "p", Target: "t"}) {
				t.Errorf("%s: %+v", c.name, o.Watch)
			}
		}
	}
}
