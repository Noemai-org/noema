package main

// A1573 (REQ-API-001, REQ-UI-002; INV-14): the events feed words a confirmation card from the packet labels of the packs the tenants' sets verified, every pack of every set, not from the one
// single pack the process was started with. A pack's labels are a verified member of its set. Every ref, hash and label here is SYNTHETIC.

import (
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packload"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func packWithLabels(ref, hash, labels string) packset.Verified {
	m := map[string][]byte{"pack": []byte(`{}`)}
	if labels != "" {
		m["packet_labels"] = []byte(labels)
	}
	return packset.Verified{Ref: ref, ManifestSHA256: hash, Members: m}
}

func TestTheEventLabelsAreTheUnionOfTheLabelsOfEveryPackOfEverySet(t *testing.T) {
	one := packWithLabels("one@1", setsHashOne, `{"capability":{"one.cap.a":"Do A"},"reason":{"one.reason.a":"Because A"}}`)
	two := packWithLabels("two@1", setsHashTwo, `{"capability":{"two.cap.b":"Do B"},"reason":{"two.reason.b":"Because B"}}`)
	none := packWithLabels("three@1", "sha256:3333333333333333333333333333333333333333333333333333333333333333", "")
	got, err := labelsFromSets(map[string]packset.Set{"ten_a": setOf(t, one, two, none), "ten_b": setOf(t, one)})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ kind, code, want string }{{labelCapability, "one.cap.a", "Do A"}, {labelCapability, "two.cap.b", "Do B"}, {labelReason, "one.reason.a", "Because A"}, {labelReason, "two.reason.b", "Because B"}} {
		if v, ok := got.Label(c.kind, c.code); !ok || v != c.want {
			t.Errorf("%s %s = %q, %v; want %q", c.kind, c.code, v, ok, c.want)
		}
	}
	if _, ok := got.Label(labelCapability, "unknown.cap"); ok {
		t.Error("a label was made up")
	}
}

func TestTwoPacksThatLabelOneCodeDifferentlyAreRefused(t *testing.T) {
	one := packWithLabels("one@1", setsHashOne, `{"capability":{"same.cap":"Text one"}}`)
	two := packWithLabels("two@1", setsHashTwo, `{"capability":{"same.cap":"Text two"}}`)
	if _, err := labelsFromSets(map[string]packset.Set{"ten_a": setOf(t, one, two)}); err == nil {
		t.Fatal("a code two packs label differently was merged")
	}
}

func TestAPacksVerifiedMembersCarryItsPacketLabels(t *testing.T) {
	if got := membersOf(packload.Pack{Pack: []byte(`{}`), PacketLabels: []byte(`{"capability":{"c":"x"}}`)})["packet_labels"]; string(got) != `{"capability":{"c":"x"}}` {
		t.Errorf("packet_labels member = %q", got)
	}
}
