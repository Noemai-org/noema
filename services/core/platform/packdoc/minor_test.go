package packdoc_test

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

// EXE-18 (AGENT-15, INV-16): every read of a pack.v3 document takes the minors the core knows and refuses any other, with or without a member it does not know. SYNTHETIC.
func TestEveryReadOfAPackTakesTheKnownMinorsAndRefusesAnyOther(t *testing.T) {
	for version, known := range map[string]bool{"3.0": true, "3.1": true, "3.2": true, "3.3": false, "3.9": false, "3.10": false, "3.1.1": false, "3.01": false, "3.": false, "3": false} {
		raw := edited(t, func(d map[string]any) { d["schema_version"] = version; delete(d, "handoff") })
		for read, call := range map[string]func() error{
			"Decode":          func() error { _, err := packdoc.Decode(raw); return err },
			"DecodeGoverned":  func() error { _, _, err := packdoc.DecodeGoverned(raw); return err },
			"HandoffOf":       func() error { _, err := packdoc.HandoffOf(raw); return err },
			"AdapterBindings": func() error { _, err := packdoc.AdapterBindings(raw); return err },
		} {
			if err := call(); known && err != nil || !known && !errors.Is(err, packdoc.ErrDecode) {
				t.Errorf("%s of %q: %v; known %v", read, version, err, known)
			}
		}
	}
}
