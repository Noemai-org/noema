package packload_test

// SYNTHETIC. A1336 (REQ-TRU-017; INV-14): the manifest may list one file of kind `packet_labels`. It is hash-pinned like the others and a second one is refused. A manifest
// that lists none still loads and serves none: whoever composes the explainer names that gap.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const (
	plRel  = "demo/labels/packet_labels.json"
	plBody = `{"schema_version":"1.0","pack_id":"demo","label":"SYNTHETIC"}`
)

func withPacketLabels(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write(plRel, plBody)
	w.list = append(w.list, entry{"packet_labels", plRel, sum(plBody)})
	w.seal()
	return w
}

func TestAListedPacketLabelsLoadsWithItsVerifiedBytes(t *testing.T) {
	p, err := withPacketLabels(t).load()
	if err != nil || string(p.PacketLabels) != plBody {
		t.Fatalf("%q %v", p.PacketLabels, err)
	}
}

func TestAManifestWithNoPacketLabelsLoadsAndServesNone(t *testing.T) {
	p, err := newWorld(t).load()
	if err != nil || p.PacketLabels != nil {
		t.Fatalf("%q %v", p.PacketLabels, err)
	}
}

func TestAChangedOrSecondPacketLabelsIsRefused(t *testing.T) {
	w := withPacketLabels(t)
	w.write(plRel, plBody+" ")
	p, err := w.load()
	wantErr(t, "changed", err, packload.ErrHash, p)
	w = withPacketLabels(t)
	w.write("demo/labels/packet_labels_2.json", plBody)
	p, err = w.load()
	wantErr(t, "a second file beside it", err, packload.ErrUnlisted, p)
	w.list = append(w.list, entry{"packet_labels", "demo/labels/packet_labels_2.json", sum(plBody)})
	w.seal()
	if _, err = w.load(); !errors.Is(err, packload.ErrManifest) {
		t.Fatalf("two entries: %v", err)
	}
}
