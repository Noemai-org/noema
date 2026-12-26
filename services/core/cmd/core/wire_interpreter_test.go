package main

// UND-08 (A790, A798; REQ-INT-002, REQ-AUD-001, EC-E16): the real core never builds an Interpreter that would drop the provider failovers of a turn without an error. The Interpreter itself allows
// none, so the composition refuses it, and every production place goes through that one check. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// composedParts stands in for the required parts of a configuration; nothing calls it.
type composedParts struct{}

var errNotCalled = errors.New("not called")

func (composedParts) Compile(context.Context, understanding.CompileRequest) (understanding.Compiled, error) {
	return understanding.Compiled{}, errNotCalled
}
func (composedParts) Admit([]byte, understanding.Session, string) (understanding.Admission, error) {
	return understanding.Admission{}, errNotCalled
}
func (composedParts) Save(context.Context, string, intentstore.Admitted) (intentstore.Ref, error) {
	return intentstore.Ref{}, errNotCalled
}

func TestTheCompositionRefusesAnInterpreterThatWouldNotRecordFailovers(t *testing.T) {
	rec := &interpreter.RecordRecorder{}
	cfg := interpreter.Config{Compiler: composedParts{}, Gate: composedParts{}, Recorder: rec, Saver: composedParts{}, Failovers: rec}
	if in, err := composedInterpreter(cfg); err != nil || in == nil {
		t.Fatalf("a whole configuration: %v, %v; want an Interpreter", in, err)
	}
	cfg.Failovers = nil
	if in, err := composedInterpreter(cfg); !errors.Is(err, errNoFailoverRecorder) || in != nil {
		t.Errorf("no failover recorder: %v, %v; want a refusal and no Interpreter", in, err)
	}
	cfg.Failovers = (*interpreter.RecordRecorder)(nil)
	if in, err := composedInterpreter(cfg); !errors.Is(err, errNoFailoverRecorder) || in != nil {
		t.Errorf("a typed nil failover recorder: %v, %v; want a refusal and no Interpreter", in, err)
	}
	cfg.Failovers, cfg.Gate = rec, nil
	if in, err := composedInterpreter(cfg); err == nil || in != nil {
		t.Errorf("no gate: %v, %v; the Interpreter's own refusal must still hold", in, err)
	}
}

// Every call of interpreter.New in the core's composition is the one inside composedInterpreter, so a new place cannot leave the check out.
func TestEveryProductionInterpreterGoesThroughTheCheck(t *testing.T) {
	files, err := os.ReadDir(".")
	must(t, err)
	calls := map[string]int{}
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), f.Name(), nil, 0)
		must(t, err)
		ast.Inspect(parsed, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if x, ok := sel.X.(*ast.Ident); ok && x.Name == "interpreter" && sel.Sel.Name == "New" {
				calls[f.Name()]++
			}
			return true
		})
	}
	if len(calls) != 1 || calls["wire_interpreter.go"] != 1 {
		t.Errorf("interpreter.New is used in %v; want once, in wire_interpreter.go", calls)
	}
}
