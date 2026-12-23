package main

// TRU-06 (REQ-TRU-006, REQ-STM-001; A640, A660, A612; INV-14, INV-16, INV-19): the Clocks input of T12 carries the pack's own priority routing, read from the bytes the manifest pinned. A pack that
// declares a clock and pins no routing leaves Clocks a named gap; a routing that is present and unusable stops the start. A pack of a tenant's set never takes another pack's. Every value is SYNTHETIC.

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/priorityrouting"
	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

func TestTheClocksInputCarriesThePacksOwnPriorityRouting(t *testing.T) {
	in := tiInWithLists(t)
	pinned, err := priorityrouting.Parse(in.Verified.PriorityRouting)
	if err != nil {
		t.Fatal(err)
	}
	got, err := buildTrustInputs(in)
	if err != nil || got.Clocks == nil {
		t.Fatalf("Clocks %v, %v", got.Clocks, err)
	}
	set, err := got.Clocks.Applicable(tiDeadline(t), intake.ClockQuery{TenantID: "ten_aa", IntentNode: ckNodeNoClock})
	if err != nil || set.Priorities == nil {
		t.Fatalf("the clock set carries no priority routing (%v)", err)
	}
	for _, phase := range []clocks.Phase{clocks.NotStarted, clocks.Running, clocks.AtRisk, clocks.Breached} {
		want, listed := pinned.Lookup(string(phase))
		e, ok := set.Priorities.Lookup(string(phase))
		if !ok || !listed || string(e.Priority) != string(want.Priority) || e.OwnerQueue != want.OwnerQueue {
			t.Errorf("%s routes to %+v (%v), want the pinned %+v", phase, e, ok, want)
		}
	}
	if e, ok := set.Priorities.Lookup("PAUSED"); ok || e != (clocks.Entry{}) {
		t.Errorf("a phase the pack does not list routes to %+v", e)
	}
}

func TestClocksWithoutAPriorityRoutingIsAGapAndAnUnusableOneIsAnError(t *testing.T) {
	in := tiInWithLists(t)
	in.Verified.PriorityRouting = nil
	got, err := buildTrustInputs(in)
	if err != nil || got.Clocks != nil || !slices.Contains(got.Gaps, "Clocks") {
		t.Errorf("no routing pinned: Clocks %v, gaps %v, %v; want a named gap", got.Clocks, got.Gaps, err)
	}
	in.Verified.PriorityRouting = []byte(`{"phases":{}}`)
	var ie *inputsError
	if _, err := buildTrustInputs(in); !errors.As(err, &ie) {
		t.Errorf("an unusable routing: %v; want an *inputsError", err)
	}
}

func TestAPackThatDeclaresNoClockNeedsNoPriorityRouting(t *testing.T) { // A1359: with nothing to route, its Clocks input is not a gap
	in := tiInWithLists(t)
	var pack map[string]json.RawMessage
	if err := json.Unmarshal(in.Verified.Pack, &pack); err != nil {
		t.Fatal(err)
	}
	var profiles []map[string]json.RawMessage
	if err := json.Unmarshal(pack["trust_profiles"], &profiles); err != nil {
		t.Fatal(err)
	}
	for _, p := range profiles {
		p["clocks"] = json.RawMessage(`[]`)
	}
	raw, err := json.Marshal(profiles)
	if err != nil {
		t.Fatal(err)
	}
	pack["trust_profiles"], pack["clocks"] = raw, json.RawMessage(`[]`)
	if in.Verified.Pack, err = json.Marshal(pack); err != nil {
		t.Fatal(err)
	}
	in.Verified.PriorityRouting = nil
	got, err := buildTrustInputs(in)
	if err != nil || got.Clocks == nil {
		t.Fatalf("Clocks %v, gaps %v, %v; want the input", got.Clocks, got.Gaps, err)
	}
}

func TestAPackOfASetCarriesItsOwnPriorityRoutingAndNeverTheProcesss(t *testing.T) { // A1361, INV-16
	router, reg, set := packInputsFixture(t)
	base := trustInputsIn{Tenants: []string{"ten_aa"}}
	base.Verified.PriorityRouting = []byte("the process's single pack")
	pinned := 0
	for ref, rp := range router.tenants["ten_aa"].packs {
		parts, ok := reg.PartsOfSetRef("ten_aa", ref)
		if !ok {
			t.Fatalf("no parts for %q", ref)
		}
		in, err := packInputsIn(base, rp, parts)
		if err != nil {
			t.Fatal(err)
		}
		want, _ := set.Member(ref, "priority_routing")
		if string(in.Verified.PriorityRouting) != string(want) {
			t.Errorf("%s: priority routing %.40q, want the pack's own %.40q", ref, in.Verified.PriorityRouting, want)
		}
		if len(want) > 0 {
			pinned++
		}
	}
	if pinned == 0 {
		t.Error("no pack of the set pins a priority routing: the test proves nothing")
	}
}
