package console_test

// UI-08 (REQ-UI-003; the Architect's rulings of 1 Jan 2027): a person reads these words on a console screen, and the screen says Decurrent, never Noema. Every string a console package
// can put on a screen is checked: a wire identifier (a header name such as X-Noema-CSRF, an import or module path) keeps the name, because it is never shown.

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// banned are words no screen of the console prints (the Architect's rulings of 31 Dec 2026 and 1 Jan 2027, R24): the words of a support desk, and SYNTHETIC. A wire key or a JSON tag is one word with no space, so it is
// not a sentence a person reads; only SYNTHETIC in capitals and a sentence that says synthetic are refused.
func bannedWord(s string) string {
	low := strings.ToLower(s)
	if strings.Contains(s, "SYNTHETIC") || (strings.Contains(low, "synthetic") && strings.Contains(s, " ")) {
		return "SYNTHETIC"
	}
	if strings.Contains(s, " ") || strings.Contains(s, "\n") {
		for _, w := range []string{"resolution", "resolutions"} {
			if strings.Contains(low, w) {
				return w
			}
		}
	}
	return ""
}

func TestNoConsoleStringSaysNoema(t *testing.T) {
	fset := token.NewFileSet()
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if imp, ok := n.(*ast.ImportSpec); ok {
				_ = imp
				return false
			}
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			// the settings' values, the test provider and the reader's tenant kind are wire and configuration words; only what a screen prints is checked
			if w := bannedWord(s); w != "" && !strings.HasPrefix(path, "settings/") && !strings.HasPrefix(path, "oidc/idptest/") && !strings.HasPrefix(path, "read/") {
				t.Errorf("%s: the string %q holds the word %s, which no screen prints", fset.Position(lit.Pos()), s, w)
			}
			if !strings.Contains(strings.ToLower(s), "noema") {
				return true
			}
			switch {
			case strings.HasPrefix(s, "X-Noema-"), strings.Contains(s, "Noemai-org"), strings.Contains(s, "noema-"), strings.HasPrefix(s, "NOEMA_"), strings.HasPrefix(s, "__Host-noema_"), strings.HasPrefix(s, "noema.console."):
				return true
			}
			t.Errorf("%s: the string %q would name Noema to a person; say Decurrent", fset.Position(lit.Pos()), s)
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// definitions.v1.json is what the definitions screen prints: its names, sections and sentences are read by a person. Its metric ids are identifiers and keep their words.
func TestNoDefinitionSaysAWordNoScreenPrints(t *testing.T) {
	b, err := os.ReadFile("definitions/definitions.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc any
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	var walk func(key string, v any)
	walk = func(key string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, e := range x {
				walk(k, e)
			}
		case []any:
			for _, e := range x {
				walk(key, e)
			}
		case string:
			if key == "metric_id" || key == "id" {
				return
			}
			low := strings.ToLower(x)
			for _, w := range []string{"resolution", "synthetic", "noema"} {
				if strings.Contains(low, w) {
					t.Errorf("definitions: %s %q holds the word %s, which no screen prints", key, x, w)
				}
			}
		}
	}
	walk("", doc)
}
