package modesource_test

// TRU-RELEASE-2c, A2134 (REQ-TRU-017; A1895): a record directory that holds a record with ANY value in `founder_waiver` does not load, so the core cannot start with it, whatever the class of
// the tenants. A record with a null waiver loads as before. SYNTHETIC.

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
	"github.com/Noemai-org/noema/services/core/trust/modes"
)

func TestARecordDirectoryWithAnyWaiverValueDoesNotLoad(t *testing.T) {
	for name, v := range map[string]string{"a decision id": `"DEC-2026-12-22-synthetic-waiver"`, "free text": `"yes"`, "empty": `""`, "a number": `7`} {
		files := fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(strings.Replace(validRecord, `"founder_waiver":null`, `"founder_waiver":`+v, 1))}}
		_, err := modesource.LoadEvidence(files)
		if !errors.Is(err, modes.ErrWaiverField) {
			t.Errorf("%s: want ErrWaiverField, got %v", name, err)
		}
		if err != nil && (strings.Contains(err.Error(), "DEC-2026") || !strings.Contains(err.Error(), "tst.cap.example_write.json")) {
			t.Errorf("%s: the error must name the file and never the value: %v", name, err)
		}
	}
	if _, err := modesource.LoadEvidence(fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}}); err != nil {
		t.Errorf("a null waiver loads: %v", err)
	}
}
