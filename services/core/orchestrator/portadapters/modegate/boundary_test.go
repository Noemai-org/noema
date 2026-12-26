package modegate_test

// TRU-21 (REQ-TRU-017; SoT v1.18 §39 "Downgrade in flight"): a write that is already dispatched completes find_effect recovery, read-back and the verdict, so no code of those paths may ask the mode gate. This
// guard fails when one does. The mode gate lives in the grant path only: Trust's Writer before the grant, Execution's controller before the spend.

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRecoveryReadBackAndVerdictNeverAskTheModeGate(t *testing.T) {
	core := filepath.Join("..", "..", "..")
	paths := []string{"outcome", filepath.Join("execution", "recovery"), filepath.Join("orchestrator", "recovery"), filepath.Join("orchestrator", "verdictlifecycle"),
		filepath.Join("execution", "controller", "recover.go")}
	banned := []string{"trust/modes", "portadapters/modegate", "ModeGate", "ModeAnswer", "c.Modes", ".Modes."}
	files := 0
	for _, p := range paths {
		root := filepath.Join(core, p)
		if _, err := os.Stat(root); err != nil {
			t.Fatalf("%s: %v (the guard names a path that does not exist)", p, err)
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			files++
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, b := range banned {
				if strings.Contains(string(raw), b) {
					t.Errorf("%s mentions %q: recovery, read-back and the verdict never ask the mode gate", path, b)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 10 {
		t.Errorf("the guard read %d files: it is not reading the paths it names", files)
	}
}
