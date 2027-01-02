package signing_test

// TRU-14, A2411, R17 (REQ-AUD-006; INV-10, INV-11): major 7 of the Record event has its own label, and a major of which the prefix is only "7" does not.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/signing"
)

func TestMajorSevenHasItsOwnRecordEventLabel(t *testing.T) {
	for _, c := range []struct {
		version string
		want    signing.Tag
	}{
		{"7.0", signing.RecordEventV7Tag}, {"7.4", signing.RecordEventV7Tag}, {"70.0", signing.RecordEventTag}, {"17.0", signing.RecordEventTag}, {"6.0", signing.RecordEventV6Tag}, {"8.0", signing.RecordEventV8Tag},
	} {
		if got := signing.RecordEventTagFor(c.version); got != c.want {
			t.Errorf("RecordEventTagFor(%q) = %q, want %q", c.version, got, c.want)
		}
	}
	if string(signing.RecordEventV7Tag) != "noema/record-event/v7\n" {
		t.Errorf("the v7 label is %q", signing.RecordEventV7Tag)
	}
}
