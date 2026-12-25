package packpin

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// REQ-PCK-001, INV-21: the identity is the manifest's own, with its version.
func TestTheIdentityIsTheManifestsOwn(t *testing.T) {
	if got := Mapping("fintech"); !regexp.MustCompile(`^[a-z][a-z0-9_.]*@[1-9][0-9]*$`).MatchString(got) {
		t.Errorf("Mapping = %q", got)
	}
}

// A manifest that is missing, is not JSON or names no mapping gives no identity.
func TestAnUnusableManifestGivesNoIdentity(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"broken": `{`, "no expected": `{}`, "empty": `{"expected":{"evidence_mapping_id":""}}`} {
		p := filepath.Join(dir, "m.json")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if id, err := read(p); err == nil || id != "" {
			t.Errorf("%s: %q, %v", name, id, err)
		}
	}
	if _, err := read(filepath.Join(dir, "absent.json")); err == nil {
		t.Error("an absent manifest gave an identity")
	}
	defer func() {
		if recover() == nil {
			t.Error("a pack that is not there did not stop the test")
		}
	}()
	Mapping("no_such_pack")
}
