package bridge_test

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// EXE-16 (N4; REQ-EXE-011; INV-14; A849, A850, A1893): REQ-EXE-011 ends with "No capability id, parameter name or status literal appears in the execution code". The pin of the literals that were
// left is empty, so this asserts zero capability ids: a capability is bound by the pack's descriptor.
var capabilityLiteral = regexp.MustCompile(`"[a-z]{2,8}\.cap\.[a-z_]+"`)

func TestNoCapabilityLiteralAppearsInExecutionCode(t *testing.T) { // REQ-EXE-011; INV-14
	root := filepath.Join("..") // services/core/execution
	read := 0
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, m := range capabilityLiteral.FindAllString(string(src), -1) {
			t.Errorf("a capability literal in execution code: %s in %s (bind through the pack's descriptor, REQ-EXE-011)", m, path)
		}
		read++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read < 20 {
		t.Fatalf("read %d files: the walk does not reach the execution code", read)
	}
}
