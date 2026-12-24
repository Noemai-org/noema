package main

// EXE-18 (REQ-TRU-010, REQ-RES-002; INV-14, INV-17, INV-20): the composition lets the delivery the served pack declares pass its target's facts, and nothing else. All data is SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// refusingSteps has no usable facts for any target.
type refusingSteps struct{}

func (refusingSteps) StepFacts(context.Context, trustport.SealedSnapshot, intake.RecordStep) (trustport.RecordStepFacts, error) {
	return trustport.RecordStepFacts{}, trustport.ErrStepVersion
}

func TestOnlyTheServedPacksDeliveryIsGrantedWithoutFactsOfItsTarget(t *testing.T) {
	const target = "zz.item:TX1"
	members := routeFinMembers(t)
	members["pack"] = chsPack(t).PackBytes()
	declared := map[string]map[string][]byte{"fin@1": members}
	router, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, declared), "ten_bb": routeSet(t, map[string]map[string][]byte{"fin@1": routeFinMembers(t)})})
	if err != nil {
		t.Fatal(err)
	}
	one, routed := trustWiringIn{Pack: chsPack(t)}, &routedTrust{router: router}
	evidence := firstPackID("cap.record_investigation_evidence") // a step of the same handoff that writes to the target's record
	for name, tc := range map[string]struct {
		in                 trustWiringIn
		routed             *routedTrust
		tenant, capability string
		want               error
	}{
		"one pack, its delivery":               {one, nil, "ten_aa", chsDelivery(), nil},
		"one pack, another step of a handoff":  {one, nil, "ten_aa", evidence, trustport.ErrStepVersion},
		"one pack, a governed write":           {one, nil, "ten_aa", boundCapability, trustport.ErrStepVersion},
		"one pack that declares no handoff":    {trustWiringIn{Pack: decPack(t)}, nil, "ten_aa", chsDelivery(), trustport.ErrStepVersion},
		"a tenant's pack, its delivery":        {one, routed, "ten_aa", chsDelivery(), nil},
		"a tenant's pack, a governed write":    {one, routed, "ten_aa", boundCapability, trustport.ErrStepVersion},
		"another tenant's pack has no handoff": {one, routed, "ten_bb", chsDelivery(), errPackRouteUnknown},
	} {
		src, err := stepSourceOf(refusingSteps{}, tc.in, tc.routed)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got, err := src.StepFacts(context.Background(), trustport.SealedSnapshot{TenantID: tc.tenant}, intake.RecordStep{CapabilityID: tc.capability, TargetRef: target})
		if !errors.Is(err, tc.want) || got.Permission.Valid() != (tc.want == nil) {
			t.Errorf("%s: %+v, %v; want %v", name, got, err, tc.want)
		}
		if tc.want == nil && (got.Permission.Capability() != tc.capability || got.Permission.Target() != target || len(got.TargetVersions) != 0 || got.Slot != nil) {
			t.Errorf("%s: %+v; want a permission for this delivery alone", name, got)
		}
	}
}
