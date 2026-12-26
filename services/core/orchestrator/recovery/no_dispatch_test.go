package recovery

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
)

const (
	coreModule   = "github.com/Noemai-org/noema/services/core/"
	orchestrates = coreModule + "orchestrator"
)

// mayWrite is every part of the core that issues a grant, spends one, dispatches, or reaches a target, and the workflow engine that could do it for a caller. trust stands in it as it always did:
// a grant is issued there.
var mayWrite = []string{"trust", "execution", "adapters", "workflows", "outcome", "orchestrator/portadapters", "cmd"}

// usesOfOrchestrator are the names of the orchestrator this package may use: the stored values, its two read-only ports and the errors it tells apart. A runner, an Executor, a write port or
// Trust's own port is not among them, so none can be called here.
var usesOfOrchestrator = []string{"Session", "Turn", "Investigation", "Decision", "Result", "Receipt", "State", "Journal", "Admissions",
	"ErrStaleVersion", "ErrOutcomeUnknown", "ErrCompensated", "ErrNotResumable", "ErrRecoveryBudgetSpent", "ErrNotBound", "ErrNoGrant"}

// ports are the interfaces this package declares, with every method they have. Resumer is the one port through which Trust may be asked again (A1953).
var ports = map[string][]string{"Reader": {"Idle"}, "SessionReader": {"SessionOf"}, "Resumer": {"RecoverWrite"}}

// STM-05 (A1953, A490; INV-01, INV-03, INV-15, AGENT-08): recovery may ask Trust again through one port, and no file of this package can reach a dispatch, a grant issue or a connector: not by an
// import, directly or through any package of the core it imports, not by a name of the orchestrator, and not by a port it declares.
func TestRecoveryCannotReachADispatchAGrantIssueOrAConnector(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files: %v", err)
	}
	fset, declared := token.NewFileSet(), map[string][]string{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		if _, err := os.Stat(f); err != nil {
			t.Fatal(err)
		}
		file, err := parser.ParseFile(fset, f, nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, imp := range file.Imports {
			p := strings.Trim(imp.Path.Value, `"`)
			if strings.Contains(p, "/trust/") || strings.HasSuffix(p, "/trust") || strings.Contains(p, "portadapters/trust") {
				t.Errorf("%s imports %s: Trust is asked through the Resumer port, never directly", f, p)
			}
		}
		for _, bad := range reaches(t, file) {
			t.Errorf("%s: %s", f, bad)
		}
		for name, methods := range interfacesOf(file) {
			declared[name] = methods
		}
	}
	if len(declared) != len(ports) {
		t.Errorf("the package declares the ports %v, want %v", declared, ports)
	}
	for name, methods := range ports {
		if !slices.Equal(declared[name], methods) {
			t.Errorf("port %s has the methods %v, want %v: a new method is a new reach", name, declared[name], methods)
		}
	}
	if r, err := (NoDispatch{}).Execute(context.Background(), orchestrator.Session{}, "grt_AA11"); !errors.Is(err, ErrNoDispatch) || r != (orchestrator.Receipt{}) {
		t.Errorf("NoDispatch answered %+v, %v: the one Executor of this package must refuse everything", r, err)
	}
}

// The check above is only worth its teeth: each way back to a write is planted in a file of the package and must be found.
func TestTheReachCheckFindsEachPlantedWayToAWrite(t *testing.T) {
	const head = "package recovery\nimport \"" + orchestrates + "\"\n"
	for name, src := range map[string]string{
		"an import of a dispatcher":          "package recovery\nimport _ \"" + coreModule + "execution/controller\"\n",
		"an import of the grant issue":       "package recovery\nimport _ \"" + coreModule + "trust/recorder\"\n",
		"an import that reaches a connector": "package recovery\nimport _ \"" + coreModule + "cmd/core\"\n",
		"the workflow engine":                "package recovery\nimport _ \"go.temporal.io/sdk/client\"\n",
		"a renamed import":                   "package recovery\nimport o \"" + orchestrates + "\"\nvar _ o.Turn\n",
		"a dot import":                       "package recovery\nimport . \"" + orchestrates + "\"\nvar _ Turn\n",
		"an executor":                        head + "func f(x orchestrator.Executor) {}\n",
		"the write runner":                   head + "func f(x *orchestrator.WriteRunner) {}\n",
		"Trust's own port":                   head + "func f(x orchestrator.Trust) {}\n",
		"a call of a dispatch":               "package recovery\nfunc f(x interface{ Execute() }) { x.Execute() }\n",
		"a resume that may write":            "package recovery\nfunc f(x interface{ ResumeWrite() }) { x.ResumeWrite() }\n",
	} {
		t.Run(name, func(t *testing.T) {
			file, err := parser.ParseFile(token.NewFileSet(), "planted.go", src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(reaches(t, file)) == 0 {
				t.Error("the planted way to a write was not found")
			}
		})
	}
}

// writes are the methods by which the core spends, dispatches, issues or decides, whatever the type they are called on.
var writes = []string{"Execute", "ExecuteGrant", "Dispatch", "Spend", "RunWrite", "ResumeWrite", "ContinueAfterConfirmation", "Decide", "Evaluate", "Issue", "IssueGrants", "NewWriteRunner"}

// reaches names every way in which file can reach a write.
func reaches(t *testing.T, file *ast.File) []string {
	t.Helper()
	var out []string
	for _, imp := range file.Imports {
		p := strings.Trim(imp.Path.Value, `"`)
		if p == orchestrates && imp.Name != nil {
			out = append(out, "imports the orchestrator under another name, which hides what it uses")
		}
		for _, w := range writersBehind(t, p, map[string]bool{}) {
			out = append(out, "import of "+p+" reaches "+w)
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		s, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if x, ok := s.X.(*ast.Ident); ok && x.Name == "orchestrator" && !slices.Contains(usesOfOrchestrator, s.Sel.Name) {
			out = append(out, "uses orchestrator."+s.Sel.Name)
		}
		if slices.Contains(writes, s.Sel.Name) {
			out = append(out, "calls "+s.Sel.Name)
		}
		return true
	})
	return out
}

// writersBehind walks the core packages behind an import, itself included, and names those that may write.
func writersBehind(t *testing.T, path string, seen map[string]bool) []string {
	t.Helper()
	if strings.HasPrefix(path, "go.temporal.io/") {
		return []string{path}
	}
	rel, ok := strings.CutPrefix(path, coreModule)
	if !ok || seen[path] {
		return nil
	}
	seen[path] = true
	for _, w := range mayWrite {
		if rel == w || strings.HasPrefix(rel, w+"/") {
			return []string{path}
		}
	}
	files, err := filepath.Glob(filepath.Join("..", "..", filepath.FromSlash(rel), "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no source files of %s: %v", path, err)
	}
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, imp := range file.Imports {
			out = append(out, writersBehind(t, strings.Trim(imp.Path.Value, `"`), seen)...)
		}
	}
	return out
}

// interfacesOf is every interface file declares, with its methods in order; an embedded interface is named as a method, so it cannot hide one.
func interfacesOf(file *ast.File) map[string][]string {
	out := map[string][]string{}
	ast.Inspect(file, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok {
			return true
		}
		it, ok := ts.Type.(*ast.InterfaceType)
		if !ok {
			return true
		}
		methods := []string{}
		for _, m := range it.Methods.List {
			if len(m.Names) == 0 {
				methods = append(methods, "(embedded)")
			}
			for _, n := range m.Names {
				methods = append(methods, n.Name)
			}
		}
		out[ts.Name.Name] = methods
		return true
	})
	return out
}
