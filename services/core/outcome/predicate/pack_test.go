package predicate_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	op "github.com/Noemai-org/noema/services/core/outcome/predicate"
)

func fintech(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// REQ-VER-002: every outcome definition of the fintech pack type-checks against its own descriptors at load, and the
// definition that counts what a write made has the settle window of SoT 15.3.
func TestTheFintechPackLoadsAndEveryOutcomeTypeChecks(t *testing.T) {
	p, err := op.LoadPack(fintech(t))
	if err != nil {
		t.Fatal(err)
	}
	counted := 0
	for id, d := range p.Definitions {
		if !strings.HasPrefix(d.SuccessPredicate, "count(") {
			continue
		}
		if counted++; d.SettleWindowSecs != 30 {
			t.Errorf("%s: settle window = %d, want 30 (SoT 15.3)", id, d.SettleWindowSecs)
		}
	}
	if counted != 3 {
		t.Fatalf("%d outcomes count what a write made, want one for each of the three writes", counted)
	}
	if _, ok := p.Scope.Entities["correction"]["corrects"]; !ok {
		t.Fatal("the correction descriptor lost corrects")
	}
}

// countOfOne is a predicate of a write made once: without its comparison it is a number.
var countOfOne = regexp.MustCompile(`(count\(correction where [^)]*\)) == 1`)

// REQ-VER-002 acceptance: a predicate referencing an unknown field fails at load, and a non-Boolean predicate does too.
func TestAPredicateWithAnUnknownFieldOrTypeDoesNotLoad(t *testing.T) {
	good := string(fintech(t))
	for name, mutate := range map[string]func(string) string{
		"an unknown field": func(s string) string {
			return strings.Replace(s, "correction.corrects == subject_resource", "correction.made_for == subject_resource", 1)
		},
		"an unknown entity": func(s string) string { return strings.Replace(s, "count(correction where", "count(ticket where", 1) },
		"an unknown variable": func(s string) string {
			return strings.Replace(s, "correction.corrects == subject_resource", "correction.corrects == who", 1)
		},
		"a non-Boolean result": func(s string) string {
			return countOfOne.ReplaceAllString(s, "$1")
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := mutate(good)
			if bad == good {
				t.Fatal("the mutation did not change the pack")
			}
			if _, err := op.LoadPack([]byte(bad)); err == nil {
				t.Fatal("the pack loaded")
			}
		})
	}
}

func TestCompileRefusesAProgramThatIsNotBoolean(t *testing.T) {
	sc := ip.Scope{Entities: map[string]map[string]ip.Type{"case": {"id": ip.Reference}}, Variables: map[string]ip.Type{}}
	if _, err := op.Compile("count(case where case.id == case.id)", sc); err == nil {
		t.Fatal("a predicate that returns an Integer compiled")
	}
}

// A pack that is ambiguous or misspelled does not load: no later duplicate wins, no unknown field is ignored, no settle
// window is guessed (REQ-VER-002, fail closed).
func TestAnAmbiguousOrMisspelledPackDoesNotLoad(t *testing.T) {
	good := string(fintech(t))
	dupOutcome := func(s string) string {
		// Insert a second definition with an existing ID in front of the first real definition (the first "outcome_id" key).
		k := strings.LastIndex(s[:strings.Index(s, `"outcome_id"`)], "{")
		id := s[strings.Index(s, `"outcome_id"`):]
		id = id[:strings.Index(id, ",")]
		return s[:k] + `{` + id + `, "intent_nodes": ["x"], "success_predicate": "exists(correction where correction.corrects == correction.corrects)", "intermediate_states": [], "terminal_states": ["ACHIEVED"], "settle_window_seconds": 0, "verification_sources": [{"source": "x", "priority": 1}], "compensation": "none_required", "explanation_templates": ["x"]}, ` + s[k:]
	}
	for name, mutate := range map[string]func(string) string{
		"a duplicate outcome ID": dupOutcome,
		"a misspelled definition field": func(s string) string {
			return strings.Replace(s, `"settle_window_seconds": 30`, `"settle_window_second": 30`, 1)
		},
		"a negative settle window": func(s string) string {
			return strings.Replace(s, `"settle_window_seconds": 30`, `"settle_window_seconds": -30`, 1)
		},
		"a settle window that overflows a duration": func(s string) string {
			return strings.Replace(s, `"settle_window_seconds": 30`, `"settle_window_seconds": 9007199254740991`, 1)
		},
		"a missing settle window": func(s string) string { return strings.Replace(s, `"settle_window_seconds": 30,`, ``, 1) },
		"a misspelled outcome_definitions key": func(s string) string {
			// Nested trust profiles repeat this key; the pack's own top-level key is the last occurrence.
			k := strings.LastIndex(s, `"outcome_definitions"`)
			return s[:k] + `"outcome_defintions"` + s[k+len(`"outcome_definitions"`):]
		},
		"a misspelled evidence_descriptors key": func(s string) string {
			return strings.Replace(s, `"evidence_descriptors"`, `"evidence_descriptor"`, 1)
		},
		"a misspelled predicate_variables key": func(s string) string {
			return strings.Replace(s, `"predicate_variables"`, `"predicate_variable"`, 1)
		},
		"an outcome definition with an empty ID": func(s string) string {
			k := strings.Index(s, `"outcome_id"`)
			e := k + strings.Index(s[k:], `,`)
			return s[:k] + `"outcome_id": ""` + s[e:]
		},
		"an outcome definition with no ID": func(s string) string {
			k := strings.Index(s, `"outcome_id"`)
			e := k + strings.Index(s[k:], `,`) + 1
			return s[:k] + s[e:]
		},
		"a duplicate descriptor entity": func(s string) string {
			return strings.Replace(s, `"entity": "hold"`, `"entity": "correction"`, 1)
		},
	} {
		t.Run(name, func(t *testing.T) {
			bad := mutate(good)
			if bad == good {
				t.Fatal("the mutation did not change the pack")
			}
			if _, err := op.LoadPack([]byte(bad)); err == nil {
				t.Fatal("the pack loaded")
			}
		})
	}
}
