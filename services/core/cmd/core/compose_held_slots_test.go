package main

// EXE-05 (REQ-EXE-009, INV-12, INV-37; SYNTHETIC): Trust's view of the effect slots answers for the tenant's own slot, for the family the pack declares, and is an error where it cannot answer.

import (
	"context"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func TestHeldSlotsAnswersForTheTenantsOwnSlotAndNeverGuesses(t *testing.T) {
	t.Parallel()
	mine, other := &rsView{held: true}, &rsView{}
	h := &heldSlots{families: map[string]string{"x.cap.governed": "x.slot.a"}, timeout: time.Second}
	svc := &intake.Service{}
	plugHeldSlots(svc, h, nil)
	if svc.Slots != nil {
		t.Fatal("a view was plugged with no Execution side")
	}
	plugHeldSlots(svc, h, map[string]slotReader{"ten_mine": mine, "ten_other": other, "ten_nil": nil})
	if svc.Slots == nil {
		t.Fatal("no view was plugged")
	}
	for _, c := range []struct {
		name, tenant, capability, target string
		held, fails                      bool
	}{
		{"the tenant's own held slot", "ten_mine", "x.cap.governed", "kind:TX1", true, false},
		{"another tenant's free slot", "ten_other", "x.cap.governed", "kind:TX1", false, false},
		{"a capability with no slot", "ten_mine", "x.cap.other", "kind:TX1", false, false},
		{"a tenant with no view", "ten_none", "x.cap.governed", "kind:TX1", false, true},
		{"a tenant with a nil view", "ten_nil", "x.cap.governed", "kind:TX1", false, true},
		{"a target that forms no key", "ten_mine", "x.cap.governed", "", false, true},
	} {
		held, err := svc.Slots.Held(context.Background(), c.tenant, c.capability, c.target)
		if held != c.held || (err != nil) != c.fails {
			t.Errorf("%s: %v, %v; want %v, fails %v", c.name, held, err, c.held, c.fails)
		}
	}
	if len(mine.asked) != 1 || len(other.asked) != 1 {
		t.Errorf("asked mine %v, other %v; want one each", mine.asked, other.asked)
	}
}

// With pack sets, the family is the one the tenant's own pack declares. A capability no pack of the tenant declares is an error, and so is a tenant with no set.
func TestHeldSlotsReadsTheFamilyOfTheTenantsOwnPack(t *testing.T) {
	t.Parallel()
	router, err := newPackRouter(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{routeFinRef: routeFinWith(t, nil)})})
	if err != nil {
		t.Fatal(err)
	}
	fams, err := slotFamilies(router.tenants["ten_aa"].packs[routeFinRef].Raw)
	if err != nil {
		t.Fatal(err)
	}
	governed := ""
	for id, family := range fams {
		if family == "x.slot.a" {
			governed = id
		}
	}
	h, err := newHeldSlots(nil, router, time.Second)
	if err != nil || governed == "" {
		t.Fatalf("%v; the governed capability is %q", err, governed)
	}
	view := &rsView{held: true}
	plugHeldSlots(&intake.Service{}, h, map[string]slotReader{"ten_aa": view, "ten_bb": view})
	if held, err := h.Held(context.Background(), "ten_aa", governed, "kind:TX1"); err != nil || !held {
		t.Errorf("the pack's governed write: %v, %v; want held", held, err)
	}
	if held, err := h.Held(context.Background(), "ten_aa", "x.cap.unknown", "kind:TX1"); err == nil || held {
		t.Errorf("a capability of no pack: %v, %v; want an error", held, err)
	}
	if held, err := h.Held(context.Background(), "ten_bb", governed, "kind:TX1"); err == nil || held {
		t.Errorf("a tenant with no set: %v, %v; want an error", held, err)
	}
}
