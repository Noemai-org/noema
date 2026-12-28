package adapters_test

// A2309 (REQ-CAP-002, REQ-EXE-011; INV-03, INV-14): there is no case system in the POC. Noema's core holds no client, connector, reader or setting of one, so nothing can write to it: a handoff
// lives in the console and on the Record. This reads the core's own source, because a path that is not there cannot be called.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTheCoreHoldsNoPathToACaseSystem(t *testing.T) {
	gone := []string{"NOEMA_CASE_", "NOEMA_EVIDENCE_SOURCE_CASE", "NOEMA_EVIDENCE_CASE_KIND", "NOEMA_EVIDENCE_SOURCE_COMPLAINT", "NOEMA_EVIDENCE_COMPLAINT_KIND", "NOEMA_TRUST_ESCALATION_GRAPH",
		"adapters/caseconnector", "execution/casesource", "evidence/caseread", "CaseClient"}
	read := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		read++
		for _, s := range gone {
			if strings.Contains(string(src), s) {
				t.Errorf("%s names %s", path, s)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if read < 400 {
		t.Fatalf("read %d files: the walk does not reach the core", read)
	}
}
