// Package packpin gives a test the identity a pack's own manifest expects of its evidence mapping, `<id>@<version>` (PCK-02; REQ-PCK-001, INV-14, A1053). A test that wrote the version down
// would have to change with the pack, and a pack change may not touch the core. tools/packcheck still proves that the manifest and the file agree. Tests only: no production code imports it.
package packpin

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// Mapping is `expected.evidence_mapping_id` of packs/<pack>/manifest.v3.json. It panics when the manifest cannot be read or names none: a test must never go on with an empty identity.
func Mapping(pack string) string {
	_, here, _, ok := runtime.Caller(0)
	if !ok {
		panic("packpin: the source directory is unknown")
	}
	id, err := read(filepath.Join(filepath.Dir(here), "..", "..", "..", "..", "packs", pack, "manifest.v3.json"))
	if err != nil {
		panic(err)
	}
	return id
}

func read(path string) (string, error) {
	raw, err := os.ReadFile(path) // #nosec G304 -- the path is a pack pin file named by the build, not by a request
	if err != nil {
		return "", fmt.Errorf("packpin: %w", err)
	}
	var doc struct {
		Expected struct {
			Mapping string `json:"evidence_mapping_id"`
		} `json:"expected"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return "", fmt.Errorf("packpin: %w", err)
	}
	if doc.Expected.Mapping == "" {
		return "", fmt.Errorf("packpin: %s names no evidence mapping", path)
	}
	return doc.Expected.Mapping, nil
}
