package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// us18LabelsWith is the pack's labels file with `confirmed` replaced by the entry given to the capability named.
func us18LabelsWith(t *testing.T, capability string, edit func(map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	var own map[string]map[string]any
	if json.Unmarshal(us18Labels(t), &doc) != nil || json.Unmarshal(us18Texts.Confirmed, &own) != nil {
		t.Fatal("the test texts cannot be read")
	}
	entry := own[us18Pack.Capability]
	if edit != nil {
		edit(entry)
	}
	doc["confirmed"] = map[string]any{capability: entry}
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// A1597, A1967 (REQ-TRU-009, REQ-TRU-015; INV-14): the packet of a confirmed write is the pack's words only, asks for the requirement of the rule itself and has no amount.
func TestTheConfirmedWriteCarriesThePacksOwnPacketTerms(t *testing.T) {
	pol, err := newPackConfirmationPolicy(tiPack(t).WithPacketLabels(us18Labels(t)), 7*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: us18Pack.Capability})
	if err != nil || !got.Required || got.Requirement != "SELF" || got.ExpiresIn != 7*time.Minute || got.Packet == nil {
		t.Fatalf("terms %+v, %v; want a required SELF confirmation with a packet", got, err)
	}
	if p := got.Packet; !p.NonMonetary || p.ExecutedParam != "" || p.ConnectorTier != "B" || p.Summary == "" || p.ReasonCode == "" || p.OnApprove == "" || p.OnDecline == "" {
		t.Errorf("packet terms %+v; want every text of the pack and no amount", *p)
	}
}

// The shipped pack holds no such texts yet (status/TRU-07.md names the keys): its confirmation keeps a request with no packet, which nobody can accept, and no word is made up for it.
func TestAConfirmedWriteWithNoPackTextsHasNoPacket(t *testing.T) {
	raw := tiVerified(t).PacketLabels
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	delete(doc, "confirmed")
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	pol, err := newPackConfirmationPolicy(tiPack(t).WithPacketLabels(raw), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := pol.Terms(context.Background(), intake.AdmittedIntent{RequestedCapability: us18Pack.Capability}); err != nil || !got.Required || got.Packet != nil {
		t.Errorf("terms %+v, %v; want a required confirmation with no packet", got, err)
	}
}

// A pack whose confirmation texts it may not give is not used: no packet is built from half an entry, for an action no rule asks about, for a governed write or for one that has a financial consequence.
func TestConfirmationTextsThePackMayNotGiveAreRefused(t *testing.T) {
	governed := ""
	for _, id := range tiPack(t).GovernedCapabilities() {
		governed = id
	}
	if governed == "" {
		t.Fatal("the pack governs no write")
	}
	for name, raw := range map[string][]byte{
		"a capability no rule confirms": us18LabelsWith(t, governed, nil),
		"an unknown capability":         us18LabelsWith(t, "zz.cap.unknown", nil),
		"an empty text":                 us18LabelsWith(t, us18Pack.Capability, func(e map[string]any) { e["on_approve"] = "" }),
		"no connector tier":             us18LabelsWith(t, us18Pack.Capability, func(e map[string]any) { delete(e, "connector_tier") }),
		"an unknown member":             us18LabelsWith(t, us18Pack.Capability, func(e map[string]any) { e["approver_requirement"] = "SELF" }),
	} {
		if _, err := newPackConfirmationPolicy(tiPack(t).WithPacketLabels(raw), time.Minute); err == nil {
			t.Errorf("%s: the pack was used", name)
		}
	}
	for name, c := range map[string]struct {
		capability string
		rules      map[string]string
	}{
		"a write no rule confirms":               {us18Pack.Capability, nil},
		"a governed write":                       {governed, map[string]string{governed: "SELF"}},
		"a write with a financial consequence":   {us18Pack.Financial, map[string]string{us18Pack.Financial: "SELF"}},
		"a capability the pack does not declare": {"zz.cap.unknown", map[string]string{"zz.cap.unknown": "SELF"}},
	} {
		if got, err := confirmedPackets(tiPack(t).WithPacketLabels(us18LabelsWith(t, c.capability, nil)), c.rules); err == nil {
			t.Errorf("%s: the pack was used: %v", name, got)
		}
	}
}
