package main

// A1397 (GW1; REQ-EXE-006, REQ-EXE-011, REQ-VER-001; INV-03, INV-12, INV-14): the write path serves every distinct pack of every tenant's set, one decoded descriptor per capability, and refuses
// two different descriptors for one capability. SYNTHETIC.

import (
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func TestEveryDistinctPackOfEveryTenantsSetIsServedOnceWithItsLimits(t *testing.T) {
	set := realSet(t)
	packs, err := writePacksOfSets(map[string]packset.Set{"ten_aa": set, "ten_bb": set})
	if err != nil {
		t.Fatal(err)
	}
	if len(packs) != len(realPacks) {
		t.Fatalf("%d packs served, want %d: each distinct pack once, however many tenants are bound to it", len(packs), len(realPacks))
	}
	seen := 0
	for _, p := range packs {
		if ds, ok := p.DescriptorsV3(); ok && len(ds) > 0 {
			seen++
		}
		if len(p.LimitsFiles()) == 0 {
			t.Error("a pack is served without the limits files its manifest pins")
		}
	}
	if seen != len(realPacks) {
		t.Errorf("%d packs carry descriptors at v3, want %d", seen, len(realPacks))
	}
}

func TestTheUnionOfDescriptorsHasEachCapabilityOnceAndRefusesTwoDifferentOnesForOne(t *testing.T) {
	packs, err := writePacksOfSets(map[string]packset.Set{"ten_aa": realSet(t)})
	if err != nil {
		t.Fatal(err)
	}
	var want int
	for _, p := range packs {
		ds, _ := p.DescriptorsV3()
		want += len(ds)
	}
	got, err := unionDescriptors(packs)
	if err != nil || len(got) != want {
		t.Fatalf("%d descriptors %v, want %d", len(got), err, want)
	}
	again, err := unionDescriptors(append(append([]*trustpack.Pack(nil), packs...), packs[0]))
	if err != nil || len(again) != want {
		t.Fatalf("the same pack twice: %d descriptors %v, want %d (identical is one)", len(again), err, want)
	}
	if _, err := unionOf([][]contracts.CapabilityDescriptorV3{got[:1], withBlastRadius(got[:1], "another")}); !errors.Is(err, errWritePackConflict) {
		t.Errorf("err = %v, want errWritePackConflict", err)
	}
}

func withBlastRadius(ds []contracts.CapabilityDescriptorV3, v string) []contracts.CapabilityDescriptorV3 {
	out := append([]contracts.CapabilityDescriptorV3(nil), ds...)
	out[0].BlastRadius = &v
	return out
}
