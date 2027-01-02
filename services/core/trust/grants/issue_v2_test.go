package grants_test

// A1086 (A890, A943, A1054; INV-31, INV-03, REQ-EXE-009): the Issuer issues a decision-grant.v2 that carries the key of the effect slot, formed by platform/slotkey from the slot family the
// capability's descriptor declares and the evidence-resolved subject reference, and the slot epoch. The signature is over the v2 label. All values SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/grants"
)

func slot() grants.GovernedSlot {
	return grants.GovernedSlot{Family: "zed.slot.original_debit", SubjectRef: "zed.transaction:TX88213", Epoch: 1}
}

func TestAGovernedGrantCarriesTheSlotKeyTheDerivationGivesAndTheEpoch(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(g.SchemaVersion, "2.") || g.SlotKey == nil || g.SlotEpoch == nil {
		t.Fatalf("version %q, slot key %v, epoch %v", g.SchemaVersion, g.SlotKey, g.SlotEpoch)
	}
	if string(*g.SlotKey) != "zed.slot.original_debit:zed.transaction:TX88213" || *g.SlotEpoch != 1 {
		t.Fatalf("slot key %q epoch %d", *g.SlotKey, *g.SlotEpoch)
	}
	if err := k.VerifyV2(g); err != nil {
		t.Fatalf("a freshly issued v2 grant does not verify: %v", err)
	}
}

func TestTwoCapabilitiesThatCorrectTheSameOriginalShareOneSlotKey(t *testing.T) {
	k := keys(t)
	first, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	other := step()
	other.CapabilityID = "zed.cap.record_investigation_evidence"
	other.Permission = mustPermit("zed.cap.record_investigation_evidence")
	second, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), other, slot())
	if err != nil {
		t.Fatal(err)
	}
	if *first.SlotKey != *second.SlotKey {
		t.Fatalf("%q and %q: the key follows the original, never the capability", *first.SlotKey, *second.SlotKey)
	}
}

func TestAV2GrantSignatureIsNotAV1SignatureAndTheSlotIsSigned(t *testing.T) {
	k := keys(t)
	g, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), step(), slot())
	if err != nil {
		t.Fatal(err)
	}
	moved := *g.SlotKey + "x"
	forged := g
	sk := contracts.CommonV2SlotKey(moved)
	forged.SlotKey = &sk
	if err := k.VerifyV2(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a grant whose slot key was changed verifies: %v", err)
	}
	e := int64(2)
	forged = g
	forged.SlotEpoch = &e
	if err := k.VerifyV2(forged); !errors.Is(err, grants.ErrSignature) {
		t.Fatalf("a grant whose slot epoch was changed verifies: %v", err)
	}
	forged = g
	forged.SchemaVersion = "1.0"
	if err := k.VerifyV2(forged); err == nil {
		t.Fatal("a v2 body that names major 1 verifies as v2")
	}
}

func TestAGovernedGrantIsRefusedForAnySlotThatIsNotWholeOrNotAnAllow(t *testing.T) {
	k := keys(t)
	for name, s := range map[string]grants.GovernedSlot{
		"no family":        {SubjectRef: "zed.transaction:TX1", Epoch: 1},
		"no subject":       {Family: "zed.slot.f", Epoch: 1},
		"epoch zero":       {Family: "zed.slot.f", SubjectRef: "zed.transaction:TX1"},
		"negative epoch":   {Family: "zed.slot.f", SubjectRef: "zed.transaction:TX1", Epoch: -1},
		"subject with gap": {Family: "zed.slot.f", SubjectRef: "zed.transaction:T X1", Epoch: 1},
	} {
		if _, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), step(), s); !errors.Is(err, grants.ErrSlot) {
			t.Errorf("%s: err %v; want ErrSlot", name, err)
		}
	}
	if _, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Reject), step(), slot()); !errors.Is(err, grants.ErrNotAllow) {
		t.Fatalf("a v2 grant for a non-ALLOW decision: %v", err)
	}
}

// ING-10 (A1923; design v4.3 §12; EL finding 1 on noema#1776): the grant that issues the slot key keys a governed write by its resource and its occurrence, so two
// occurrences of one resource never share a slot: a genuine second change to one record is a new effect, not a repeat refused for good. The same occurrence asked again
// is the same slot.
func TestTwoOccurrencesOfOneResourceNeverShareASlot(t *testing.T) {
	k := keys(t)
	of := func(occ string) string {
		s := slot()
		s.Occurrence = occ
		g, err := issuer(t, k).IssueV2(context.Background(), decision(t, decide.Allow), step(), s)
		if err != nil {
			t.Fatal(err)
		}
		return string(*g.SlotKey)
	}
	q1, q2, again := of("zed.request:Q1"), of("zed.request:Q2"), of("zed.request:Q1")
	if q1 == q2 {
		t.Fatalf("two occurrences of one resource share the slot %q", q1)
	}
	if q1 != again {
		t.Fatalf("the same occurrence is two slots, %q and %q", q1, again)
	}
	if want := "zed.slot.original_debit|zed.transaction:TX88213|zed.request:Q1"; q1 != want {
		t.Fatalf("slot key %q, want %q (platform/slotkey.ForOccurrence)", q1, want)
	}
}
