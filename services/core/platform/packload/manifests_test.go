package packload_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

// REQ-TRU-016 (A1180): the setting only locates, and nothing it says can leave the pack's mount.
func TestParseManifests(t *testing.T) {
	got, err := packload.ParseManifests("va@1=va/manifest.v3.json  vb@2=manifest.json")
	if err != nil || len(got) != 2 || got["va@1"] != "va/manifest.v3.json" || got["vb@2"] != "manifest.json" {
		t.Fatalf("%v %v", got, err)
	}
	for _, bad := range []string{"", "  ", "va@1", "va@1=", "va@1=.", "va@1=/etc/x", "va@1=../x", "va@1=a/../b", "va@1=a/", "va=x", "va@0=x", "VA@1=x", "v.a@1=x", "va@1=x va@1=y", "=x"} {
		if got, err := packload.ParseManifests(bad); !errors.Is(err, packload.ErrManifests) || got != nil {
			t.Errorf("%q: %v %v", bad, got, err)
		}
	}
}
