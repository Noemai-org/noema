package modesource_test

// TRU-22 (REQ-TRU-017; SoT v1.18 §39, D-25; AGENT-16): the committed capability evidence records are plain data read once, strictly, and read-only to the runtime. The repository's default is no record at all.
// SYNTHETIC.

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/modesource"
)

func TestTheDefaultIsNoRecords(t *testing.T) {
	for name, fsys := range map[string]fstest.MapFS{"nil": nil, "empty": {}, "only the notes": {"README.md": {Data: []byte("notes")}, ".gitkeep": {Data: nil}}} {
		ev, err := modesource.LoadEvidence(fsys)
		if err != nil || ev.Len() != 0 {
			t.Errorf("%s: %d records, %v", name, ev.Len(), err)
		}
	}
	var zero modesource.Evidence
	if zero.Len() != 0 || zero.For("tst.cap.example_write") != nil {
		t.Error("the zero value holds a record")
	}
}

func TestARecordIsReadByTheCapabilityItsFileIsNamedFor(t *testing.T) {
	ev, err := modesource.LoadEvidence(fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(validRecord)}})
	if err != nil || ev.Len() != 1 {
		t.Fatal(ev.Len(), err)
	}
	r := ev.For("tst.cap.example_write")
	if r == nil || string(r.CapabilityId) != "tst.cap.example_write" || ev.For("tst.cap.other") != nil {
		t.Fatalf("%+v", r)
	}
	// the answer is a copy: a caller cannot edit what the next one reads
	r.Label = "SYNTHETIC"
	if again := ev.For("tst.cap.example_write"); again == nil || again.Label != "VALIDATED" {
		t.Error("the set was changed through a returned record")
	}
}

func TestARecordTheCoreCannotReadStopsTheLoad(t *testing.T) { // a bad record is never skipped quietly
	for name, files := range map[string]fstest.MapFS{
		"not json":                    {"tst.cap.example_write.json": {Data: []byte("{")}},
		"an unknown member":           {"tst.cap.example_write.json": {Data: []byte(strings.Replace(validRecord, `"label"`, `"extra":1,"label"`, 1))}},
		"a file named for another":    {"tst.cap.other.json": {Data: []byte(validRecord)}},
		"a file that is not named id": {"record.json": {Data: []byte(validRecord)}},
		"a waiver that is free text":  {"tst.cap.example_write.json": {Data: []byte(strings.Replace(validRecord, `"record_committed_in":"0123456789abcdef"`, `"record_committed_in":"0123456789abcdef","founder_waiver":"the founder said so"`, 1))}},
		"text after the document":     {"tst.cap.example_write.json": {Data: []byte(validRecord + "{}")}},
		"a directory":                 {"sub/tst.cap.example_write.json": {Data: []byte(validRecord)}},
		"a file of another kind":      {"tst.cap.example_write.yaml": {Data: []byte(validRecord)}},
		"too large":                   {"tst.cap.example_write.json": {Data: []byte(validRecord + strings.Repeat(" ", modesource.MaxRecordBytes))}},
	} {
		if _, err := modesource.LoadEvidence(files); err == nil {
			t.Errorf("%s: loaded", name)
		}
	}
}

func TestAnErrorNamesTheFileAndNeverTheContent(t *testing.T) { // AGENT-13
	_, err := modesource.LoadEvidence(fstest.MapFS{"tst.cap.example_write.json": {Data: []byte(`{"selection_method":"SECRET-TEXT"`)}})
	if err == nil || strings.Contains(err.Error(), "SECRET-TEXT") {
		t.Fatalf("%v", err)
	}
}
