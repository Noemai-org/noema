package main

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"
)

// REQ-TRU-015, REQ-UI-001 (A1336, A1337): the approver's packet route is composed from the pack's packet labels file; each kind of code the view shows has its label, and a file with no capability
// labels is refused. SYNTHETIC pack under /packs.
func TestThePacketRouteLabelsComeFromThePacksLabelsFile(t *testing.T) {
	raw, err := os.ReadFile("../../../../packs/fintech/labels/packet_labels.json")
	if err != nil {
		t.Fatal(err)
	}
	l, err := parsePackLabels(raw)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := l.Label(labelSlotStatus, "RESERVED"); !ok || v == "" {
		t.Error("no label for the slot status RESERVED")
	}
	if len(l[labelCapability]) == 0 {
		t.Error("no capability labels")
	}
	if _, ok := l.Label(labelReason, "zz.not_a_code"); ok {
		t.Error("a code the pack does not label was labelled")
	}
	if _, err := parsePackLabels([]byte(`{"reason":{"a":"b"}}`)); !errors.Is(err, ErrPacketLabelsFile) {
		t.Errorf("error %v; want ErrPacketLabelsFile", err)
	}
}

// INV-11: a tenant with no Trust login finds no packet, never another tenant's.
func TestThePacketRowsOfATenantWithNoLoginAreNotFound(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, ok, err := (packetRows{}).Packet(ctx, "ten_x", "cfr_1"); ok || err != nil {
		t.Errorf("found=%v err=%v; want not found", ok, err)
	}
}
