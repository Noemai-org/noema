package main

// TRU-19 (A1161, A1174, A1116; N16; REQ-TRU-016, REQ-CAP-006, REQ-EXE-009; INV-12, INV-14, INV-37): the sealed facts' step source reads the slot of a governed step from the pack of the
// SNAPSHOT's tenant that declares the capability when the Trust ports are routed, and from the one pack otherwise. SYNTHETIC packs as in compose_packroute_test.go.

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestWithRoutedPortsTheStepSourceReadsTheSlotFromThePackOfTheSnapshotsTenant(t *testing.T) {
	rt, err := buildRoutedTrust(routedIn(t, syntheticEscalationGraph), routeWorld(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	src, err := stepSourceOf(&innerSteps{}, in1Pack(t), rt)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	got, err := src.StepFacts(ctx, trustport.SealedSnapshot{TenantID: "ten_aa"}, intake.RecordStep{CapabilityID: routeAcctCap, TargetRef: "acct.contact:C1"})
	if err != nil || got.Slot == nil || got.Slot.Family != "acct.slot.contact_channel" {
		t.Fatalf("acct step of a tenant bound to acct: slot %+v, err %v", got.Slot, err)
	}
	if _, err := src.StepFacts(ctx, trustport.SealedSnapshot{TenantID: "ten_zz"}, intake.RecordStep{CapabilityID: routeFinCap, TargetRef: firstPackID("account") + ":A1"}); !errors.Is(err, errPackRouteUnknown) {
		t.Fatalf("a tenant with no set: %v; want errPackRouteUnknown, never the single pack's answer", err)
	}
}

func TestWithNoRoutedPortsTheStepSourceReadsTheSlotFromTheOnePack(t *testing.T) {
	src, err := stepSourceOf(&innerSteps{}, in1Pack(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := src.(slotSteps); !ok {
		t.Fatalf("the step source is %T; want the one pack's slotSteps", src)
	}
}

// in1Pack is the wiring input with the fintech pack loaded as the one pack.
func in1Pack(t *testing.T) trustWiringIn { return routedIn(t, syntheticEscalationGraph) }
