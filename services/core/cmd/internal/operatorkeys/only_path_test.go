package operatorkeys_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TRU-22 (A2236; INV-12): the run profile is read in this package, so no command may make the verifier of the operator tokens by itself: it would take a synthetic login in a deployment.
func TestNoCommandMakesTheVerifierWithoutTheProfile(t *testing.T) {
	root, found := filepath.Join("..", "..", ".."), []string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		raw, err := os.ReadFile(path)
		if err == nil && strings.Contains(string(raw), "trust/operator\"") && strings.Contains(string(raw), "operator.NewVerifier(") {
			found = append(found, filepath.ToSlash(strings.TrimPrefix(path, root+string(filepath.Separator))))
		}
		return err
	})
	if err != nil || len(found) != 1 || found[0] != "cmd/internal/operatorkeys/profile.go" {
		t.Errorf("the verifier is made in %v (%v); want cmd/internal/operatorkeys/profile.go only", found, err)
	}
}
