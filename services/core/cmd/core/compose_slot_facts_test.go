package main

import (
	"context"
	"os"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

const governedPackFixture = "../../../../contracts/fixtures/valid/pack.v2/with_governed_write_capability.json"

type innerSteps struct{ got []intake.RecordStep }

func (s *innerSteps) StepFacts(_ context.Context, _ trustport.SealedSnapshot, st intake.RecordStep) (trustport.RecordStepFacts, error) {
	s.got = append(s.got, st)
	return trustport.RecordStepFacts{}, nil
}

// A1116 item 1, A1086, REQ-CAP-006, REQ-EXE-009 (EXE-14; SYNTHETIC pack): the composition reads each capability's slot family from the verified pack's capability descriptors
// (`governed_write.slot_key.family`) and gives a step of such a capability the first epoch; a step of any other capability gets no slot, so it is issued a v1 grant. The family is
// the pack's, never a value of the request.
func TestTheRecordFactsGiveAGovernedStepTheSlotFamilyOfItsDescriptor(t *testing.T) {
	raw, err := os.ReadFile(governedPackFixture)
	if err != nil {
		t.Fatal(err)
	}
	fam, err := slotFamilies(raw)
	if err != nil {
		t.Fatal(err)
	}
	inner := &innerSteps{}
	steps := slotSteps{Inner: inner, Families: fam}
	ctx := context.Background()
	got, err := steps.StepFacts(ctx, trustport.SealedSnapshot{}, intake.RecordStep{CapabilityID: "acct.cap.update_contact_channel", TargetRef: "acct.contact:C1"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Slot == nil || got.Slot.Family == "" || got.Slot.Epoch != 1 {
		t.Fatalf("governed step slot %+v; want the descriptor's family and epoch 1", got.Slot)
	}
	if fam["acct.cap.update_contact_channel"] != got.Slot.Family {
		t.Fatalf("slot family %q is not the descriptor's %q", got.Slot.Family, fam["acct.cap.update_contact_channel"])
	}
	for _, id := range []string{"zed.cap.create_escalation_case", "zed.cap.lookup_transaction", "zed.cap.transfer_funds", "zed.cap.no_such_capability"} {
		g, err := steps.StepFacts(ctx, trustport.SealedSnapshot{}, intake.RecordStep{CapabilityID: id, TargetRef: "zed.transaction:TX1"})
		if err != nil || g.Slot != nil {
			t.Errorf("%s: slot %+v err %v; want none", id, g.Slot, err)
		}
	}
	if len(inner.got) != 5 {
		t.Errorf("the inner step source was asked %d times; want every step", len(inner.got))
	}
}

// A pack whose capabilities cannot be read, or whose governed capability names no family, is an error with no pack content: the composition refuses it (a missing family is never
// guessed, INV-17).
func TestAPackWhoseGovernedCapabilityHasNoFamilyIsRefused(t *testing.T) {
	for name, raw := range map[string]string{
		"not json":      `{`,
		"empty family":  `{"capabilities":[{"capability_id":"acct.cap.x","governed_write":{"slot_key":{"family":"","subject":"s"}}}]}`,
		"no slot key":   `{"capabilities":[{"capability_id":"acct.cap.x","governed_write":{}}]}`,
		"repeated id":   `{"capabilities":[{"capability_id":"a.cap.x","governed_write":{"slot_key":{"family":"a.slot.f","subject":"s"}}},{"capability_id":"a.cap.x"}]}`,
		"no capability": `{"capabilities":[{"governed_write":{"slot_key":{"family":"a.slot.f","subject":"s"}}}]}`,
	} {
		if _, err := slotFamilies([]byte(raw)); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if fam, err := slotFamilies([]byte(`{"capabilities":[]}`)); err != nil || len(fam) != 0 {
		t.Errorf("a pack with no capability: %v %v", fam, err)
	}
}
