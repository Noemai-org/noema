package packload_test

// A947 (A919; A333; INV-14, INV-21): the manifest may list one file of kind `packet_labels`, the plain-language labels of the approval packet's fields. It is hash-pinned like the others, a
// second one beside it or a second entry is refused, and a manifest that lists none still loads. The core reads no label (the labels are pack data for the approver's view), so no bytes are returned.

import (
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
)

const (
	labelsRel  = "demo/labels/packet_labels.json"
	labelsBody = `{"schema_version":"1.0","pack_id":"demo","label":"SYNTHETIC","locale":"en-NG"}`
)

func withLabels(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.write(labelsRel, labelsBody)
	w.list = append(w.list, entry{"packet_labels", labelsRel, sum(labelsBody)})
	w.seal()
	return w
}

func TestAListedPacketLabelsMemberLoads(t *testing.T) {
	if _, err := withLabels(t).load(); err != nil {
		t.Fatalf("a good pack with a packet labels member was refused: %v", err)
	}
}

func TestAPacketLabelsMemberChangedAfterTheManifestIsRefused(t *testing.T) {
	w := withLabels(t)
	w.write(labelsRel, strings.Replace(labelsBody, "en-NG", "en-GB", 1))
	_, err := w.load()
	if !errors.Is(err, packload.ErrHash) {
		t.Fatalf("got %v; want ErrHash", err)
	}
	var pe *packload.Error
	if !errors.As(err, &pe) || pe.Kind != "packet_labels" {
		t.Errorf("the refusal does not name the kind: %v", err)
	}
}

func TestASecondFileBesideThePacketLabelsMemberIsRefused(t *testing.T) {
	w := withLabels(t)
	w.write("demo/labels/packet_labels.v2.json", labelsBody)
	if _, err := w.load(); !errors.Is(err, packload.ErrUnlisted) {
		t.Fatalf("got %v; want ErrUnlisted", err)
	}
}

func TestTwoPacketLabelsEntriesInTheManifestAreRefused(t *testing.T) {
	w := withLabels(t)
	w.write("demo/labels/other.json", labelsBody)
	w.list = append(w.list, entry{"packet_labels", "demo/labels/other.json", sum(labelsBody)})
	w.seal()
	if _, err := w.load(); !errors.Is(err, packload.ErrManifest) {
		t.Fatalf("got %v; want ErrManifest", err)
	}
}
