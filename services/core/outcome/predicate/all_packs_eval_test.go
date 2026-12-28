package predicate_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
	op "github.com/Noemai-org/noema/services/core/outcome/predicate"
)

// OUT-02, REQ-VER-002: "every pack outcome definition type-checks and evaluates". The shipped fintech pack has its own table (outcomes_eval_test.go); every other pack file of the
// repository has a file of the same name in packs/tests/outcome_cases. The packs are found by walking packs/, so a new pack, or a new outcome of an old one, fails here until it has
// cases. This proves the predicate layer only: it does not claim that the verifier reads these entities from a target. All data is SYNTHETIC.

const (
	packsDir       = "../../../../packs"
	packCasesDir   = packsDir + "/tests/outcome_cases" // beside the pack tests: the core names no bench pack (A964, A1164)
	fintechPack    = "fintech_v1.json"                 // its cases: TestEveryFintechOutcomeEvaluatesOnTheDataItNames
	compileOnlyDoc = "fintech_g1_compile.json"         // the model service's compile view of that pack (A1453): it carries no outcome definition
)

func TestEveryOutcomeOfEveryPackTypeChecksAndEvaluates(t *testing.T) {
	seen := map[string]bool{}
	for _, path := range packFiles(t) {
		name := filepath.Base(path)
		if seen[name] {
			t.Fatalf("two pack files are named %s: the cases are found by name", name)
		}
		seen[name] = true
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			pack, err := op.LoadPack(raw)
			if name == compileOnlyDoc {
				if err == nil {
					t.Fatal("the compile view now loads as an outcome pack: it needs evaluation cases")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(pack.Definitions) == 0 {
				t.Fatal("the pack defines no outcome: the test proves nothing")
			}
			if name != fintechPack {
				requireEveryOutcomeEvaluates(t, pack, fileCases(t, filepath.Join(packCasesDir, name)))
			}
		})
	}
	for _, must := range []string{fintechPack, compileOnlyDoc} {
		if !seen[must] {
			t.Errorf("%s was not found: the walk is looking in the wrong place, or the exception is stale", must)
		}
	}
	files, err := os.ReadDir(packCasesDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !seen[f.Name()] {
			t.Errorf("%s/%s has cases for a pack that does not exist", packCasesDir, f.Name())
		}
	}
}

// packFiles returns every JSON file under packs/ that is a pack: a document with a pack_id and intent_nodes, or with outcome definitions. The schemas, the templates and the
// fixtures are not.
func packFiles(t *testing.T) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(packsDir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && path == filepath.Join(packsDir, "fixtures") {
			return filepath.SkipDir // packs/fixtures is read by tests alone: no pack there is ever served
		}
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var top map[string]json.RawMessage
		if json.Unmarshal(raw, &top) != nil {
			return nil // a list, not a pack: LoadPack reads an object only
		}
		_, id := top["pack_id"]
		_, nodes := top["intent_nodes"]
		_, outcomes := top["outcome_definitions"]
		if (id && nodes) || outcomes {
			out = append(out, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// requireEveryOutcomeEvaluates compiles each outcome of the pack against the pack's own scope and runs its cases. An outcome with no case fails, and so does one whose cases never
// want true or never want false, a case of an outcome the pack does not define, and a case on data the pack does not declare.
func requireEveryOutcomeEvaluates(t *testing.T, pack op.Pack, tables map[string][]evalCase) {
	t.Helper()
	for id := range tables {
		if _, ok := pack.Definitions[id]; !ok {
			t.Errorf("%s has cases and is not in the pack", id)
		}
	}
	for id, def := range pack.Definitions {
		prog, err := op.Compile(def.SuccessPredicate, pack.Scope)
		if err != nil {
			t.Errorf("%s: %v", id, err)
			continue
		}
		wanted := map[bool]int{}
		for _, c := range tables[id] {
			wanted[c.want]++
			requireDeclaredData(t, id+" / "+c.name, pack.Scope, prog, c.env)
			got, err := prog.EvalBool(c.env)
			if err != nil || got != c.want {
				t.Errorf("%s / %s: got %v (err %v), want %v", id, c.name, got, err, c.want)
			}
		}
		if wanted[true] == 0 || wanted[false] == 0 {
			t.Errorf("%s has %d cases that want true and %d that want false: an outcome needs both", id, wanted[true], wanted[false])
		}
	}
}

// requireDeclaredData fails a case that would prove nothing: an entity, a field, a variable or an Enum value the pack does not declare, or a variable the predicate reads and the
// case leaves unbound (a comparison with nothing is false).
func requireDeclaredData(t *testing.T, name string, sc ip.Scope, prog *ip.Program, env ip.Env) {
	t.Helper()
	check := func(what string, typ ip.Type, declared bool, v ip.Value) {
		if !declared || typ.Kind != v.Kind || (typ.Kind == ip.KindEnum && !slices.Contains(typ.Values, v.S)) {
			t.Errorf("%s: %s holds %+v, which the pack does not declare", name, what, v)
		}
	}
	for entity, rows := range env.Entities {
		if _, ok := sc.Entities[entity]; !ok {
			t.Errorf("%s: the pack has no entity %s", name, entity)
		}
		for _, r := range rows {
			for field, v := range r {
				typ, ok := sc.Entities[entity][field]
				check(entity+"."+field, typ, ok, v)
			}
		}
	}
	for variable, v := range env.Variables {
		typ, ok := sc.Variables[variable]
		check(variable, typ, ok, v)
	}
	for _, variable := range prog.Variables() {
		if _, ok := env.Variables[variable]; !ok {
			t.Errorf("%s: the predicate reads %s and the case does not bind it", name, variable)
		}
	}
	for _, entity := range prog.Entities() {
		if _, ok := env.Entities[entity]; !ok {
			t.Errorf("%s: the predicate reads %s and the case does not say what the target holds", name, entity)
		}
	}
}
