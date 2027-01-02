package signing_test

// ING-22 (ruling of 1 Jan 2027; the Architect's answer of 2 Jan 2027: a distinct label for major 8, as A1680 did for major 6). REQ-AUD-006; INV-10, INV-11. SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

// R17 (TRU-14) changed the "7.0" row on purpose: major 7 is admitted now and has its own label (record_label_v7_test.go).
func TestMajorEightHasItsOwnRecordEventLabel(t *testing.T) {
	for _, c := range []struct {
		version string
		want    signing.Tag
	}{
		{"8.0", signing.RecordEventV8Tag}, {"8.3", signing.RecordEventV8Tag},
		{"6.0", signing.RecordEventV6Tag}, {"4.0", signing.RecordEventTag}, {"3.0", signing.RecordEventTag}, {"", signing.RecordEventTag}, {"80.0", signing.RecordEventTag},
	} {
		if got := signing.RecordEventTagFor(c.version); got != c.want {
			t.Errorf("RecordEventTagFor(%q) = %q, want %q", c.version, got, c.want)
		}
	}
	if string(signing.RecordEventV8Tag) != "noema/record-event/v8\n" {
		t.Errorf("the v8 label is %q", signing.RecordEventV8Tag)
	}
}
