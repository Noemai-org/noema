package main

// A1397 (GW1; REQ-EXE-006, REQ-EXE-011, REQ-VER-001; INV-03, INV-12, INV-14): the write path serves every distinct pack of every tenant's set, one decoded descriptor per capability, and refuses
// two different descriptors for one capability. SYNTHETIC.

import (
	"context"
	"errors"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
	verifierport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/verifier"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

func TestEveryDistinctPackOfEveryTenantsSetIsServedOnceWithItsLimits(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	if _, err := unionOf([]namedDescriptors{{pack: "syn_a@1", ds: got[:1]}, {pack: "syn_b@1", ds: withBlastRadius(got[:1], "another")}}); !errors.Is(err, errWritePackConflict) {
		t.Errorf("err = %v, want errWritePackConflict", err)
	}
}

func withBlastRadius(ds []contracts.CapabilityDescriptorV3, v string) []contracts.CapabilityDescriptorV3 {
	out := append([]contracts.CapabilityDescriptorV3(nil), ds...)
	out[0].BlastRadius = &v
	return out
}

type recordedDispatch struct{ got *[]string }

func (r recordedDispatch) Dispatch(_ context.Context, req controller.DispatchRequest) controller.TransportResult {
	*r.got = append(*r.got, req.CapabilityID)
	return controller.TransportResult{Class: controller.TransportDefect, RawCode: "REACHED_NEXT"}
}

func TestTheServedPacksAreThePackSourcesPackAndTheSetsPacksEachOnce(t *testing.T) {
	t.Parallel()
	sets := map[string]packset.Set{"ten_aa": realSet(t)}
	setPacks, err := writePacksOfSets(sets)
	if err != nil || len(setPacks) < 2 {
		t.Fatalf("%d set packs, %v", len(setPacks), err)
	}
	legacy := func(Env) (*trustpack.Pack, error) { return setPacks[0], nil }
	got, err := servedPacks(Env{}, legacy, sets)
	if err != nil || len(got) != len(setPacks) {
		t.Fatalf("%d packs served, %v; want %d: the pack source's pack that a set also holds is one pack", len(got), err, len(setPacks))
	}
	only, err := servedPacks(Env{}, legacy, nil)
	if err != nil || len(only) != 1 {
		t.Fatalf("%d packs served with no sets, %v; want 1", len(only), err)
	}
	none, err := servedPacks(Env{}, nil, nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("%d packs served with nothing configured, %v; want 0", len(none), err)
	}
	absent := func(Env) (*trustpack.Pack, error) { return nil, errPackNotConfigured }
	if got, err := servedPacks(Env{}, absent, sets); err != nil || len(got) != len(setPacks) {
		t.Fatalf("a pack source that is not configured: %d packs, %v; want the sets' %d", len(got), err, len(setPacks))
	}
}

func TestTheWriteDispatcherBindsTheCapabilitiesOfEveryServedPack(t *testing.T) {
	t.Parallel()
	packs, err := writePacksOfSets(map[string]packset.Set{"ten_aa": realSet(t)})
	if err != nil {
		t.Fatal(err)
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		t.Fatal(err)
	}
	var reached []string
	next := recordedDispatch{got: &reached}
	d, err := writePathDispatcherOf(next, packs)
	if err != nil {
		t.Fatal(err)
	}
	bound := 0
	for _, c := range ds {
		if c.AdapterBinding == nil {
			continue
		}
		bound++
		if r := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: string(c.CapabilityId), Params: map[string]any{}}); r.RawCode == "NO_ADAPTER_FOR_CAPABILITY" {
			t.Errorf("a bound capability of a served pack has no binding in the table")
		}
	}
	if bound < 2 {
		t.Fatalf("%d bound capabilities, want at least one from each of two packs", bound)
	}
	if r := d.Dispatch(context.Background(), controller.DispatchRequest{CapabilityID: "no.such.capability"}); r.RawCode != "NO_ADAPTER_FOR_CAPABILITY" {
		t.Errorf("an unknown capability reached the adapter: %q", r.RawCode)
	}
}

func TestTheStepParamPolicyIsTheUnionOfTheServedPacksAndRefusesOneCapabilityBoundTwice(t *testing.T) {
	t.Parallel()
	a := []byte(`{"outcome_bindings":[{"capability_id":"one.cap","variables":{"v":"PLAN_PARAM:p"},"disclosure":{"p":"VERBATIM"}}]}`)
	b := []byte(`{"outcome_bindings":[{"capability_id":"two.cap","variables":{"v":"PLAN_PARAM:q"},"disclosure":{"q":"MASKED"}}]}`)
	p, err := stepParamPolicyFromPacks([][]byte{a, b})
	if err != nil {
		t.Fatal(err)
	}
	for capability, param := range map[string]string{"one.cap": "p", "two.cap": "q"} {
		if bound, _ := p.Bound(capability); len(bound) != 1 || bound[param] == "" {
			t.Errorf("%s: bound %v, want the one param %s", capability, bound, param)
		}
	}
	if p, err := stepParamPolicyFromPacks([][]byte{a, a}); err == nil || p != nil {
		t.Errorf("one capability bound by two packs: %v %v, want an error and no policy", p, err)
	}
}

type namedPlans struct{ name string }

func (n namedPlans) Plan(context.Context, controller.Grant) (controller.PlanStep, error) {
	return controller.PlanStep{CapabilityID: n.name}, nil
}

func TestThePlanOfAGrantIsRecomputedByThePackThatDeclaresItsCapability(t *testing.T) {
	t.Parallel()
	routed, err := routePlans([]packPlans{{caps: []string{"one.cap"}, src: namedPlans{"first"}}, {caps: []string{"two.cap", "three.cap"}, src: namedPlans{"second"}}})
	if err != nil {
		t.Fatal(err)
	}
	for capability, want := range map[string]string{"one.cap": "first", "two.cap": "second", "three.cap": "second"} {
		step, err := routed.Plan(context.Background(), controller.Grant{CapabilityID: capability})
		if err != nil || step.CapabilityID != want {
			t.Errorf("%s: planned by %q, %v; want %q", capability, step.CapabilityID, err, want)
		}
	}
	if _, err := routed.Plan(context.Background(), controller.Grant{CapabilityID: "none.cap"}); err == nil || !errors.Is(err, errPlanRefused) {
		t.Errorf("a capability no pack declares: %v, want a refusal", err)
	}
	if _, err := routePlans([]packPlans{{caps: []string{"one.cap"}, src: namedPlans{"a"}}, {caps: []string{"one.cap"}, src: namedPlans{"b"}}}); err == nil {
		t.Error("two packs declaring one capability were routed: want an error, nothing is guessed")
	}
	if one, err := routePlans([]packPlans{{caps: []string{"one.cap"}, src: namedPlans{"only"}}}); err != nil || one == nil {
		t.Errorf("one pack: %v %v", one, err)
	}
}

func TestAPackWithNoCaseReasonsHasACatalogueThatListsNoneAndAnEmptyListIsStillRefused(t *testing.T) {
	t.Parallel()
	none, err := reasonsOfPack([]byte(`{"pack_id":"x"}`))
	if err != nil || none == nil || none.Has("ANY_REASON") {
		t.Fatalf("a pack with no case_reasons: %v, %v; want a catalogue that lists none", none, err)
	}
	listed, err := reasonsOfPack([]byte(`{"case_reasons":[{"code":"ONE"}]}`))
	if err != nil || !listed.Has("ONE") || listed.Has("TWO") {
		t.Fatalf("a pack with one reason: %v, %v", listed, err)
	}
	if c, err := reasonsOfPack([]byte(`{"case_reasons":[]}`)); err == nil {
		t.Errorf("an empty list was accepted: %v", c)
	}
}

func servedRaws(t *testing.T) [][]byte {
	t.Helper()
	packs, err := writePacksOfSets(map[string]packset.Set{"ten_aa": realSet(t)})
	if err != nil {
		t.Fatal(err)
	}
	var out [][]byte
	for _, p := range packs {
		out = append(out, p.PackBytes())
	}
	return out
}

func TestTheOutcomeOfACapabilityIsTheOneOfTheServedPackThatBindsIt(t *testing.T) {
	t.Parallel()
	raws := servedRaws(t)
	served, err := newServedOutcomes(raws)
	if err != nil {
		t.Fatal(err)
	}
	bound := 0
	for i, raw := range raws {
		own, err := newPackOutcomes(raw)
		if err != nil {
			t.Fatal(err)
		}
		for capability := range own.bindings {
			bound++
			got, err := served.For(context.Background(), "ten_aa", capability)
			want, _ := own.outcomeOf(capability)
			if err != nil || got.Definition.OutcomeID != want.Definition.OutcomeID {
				t.Errorf("pack %d, %s: outcome %q, %v; want %q", i, capability, got.Definition.OutcomeID, err, want.Definition.OutcomeID)
			}
		}
	}
	if bound < 2 {
		t.Fatalf("%d bound capabilities, want some from both packs", bound)
	}
	if _, err := served.For(context.Background(), "ten_aa", "no.such.capability"); !errors.Is(err, ErrOutcomeBinding) {
		t.Errorf("an unbound capability: %v, want ErrOutcomeBinding", err)
	}
	if _, err := served.For(context.Background(), "", "x"); !errors.Is(err, ErrOutcomeBinding) {
		t.Errorf("no tenant: %v, want ErrOutcomeBinding", err)
	}
	if _, err := newServedOutcomes(append(append([][]byte(nil), raws...), raws[0])); err == nil {
		t.Error("one capability bound by two served packs was accepted: want an error, nothing is guessed")
	}
}

type stubEffects struct{}

func (stubEffects) EffectRows(context.Context, contracts.CommonV1TenantId, string, string, string) (string, string, []map[string]any, error) {
	return "", "", nil, errors.New("not read")
}

type namedVerifier struct{ name string }

func (n namedVerifier) Verify(context.Context, outcomeverifier.Request) (outcomeverifier.Result, error) {
	return outcomeverifier.Result{Reason: outcomeverifier.Reason(n.name)}, nil
}

func TestAVerificationGoesToTheVerifierOfThePackThatDefinesItsOutcomeAndToNoOther(t *testing.T) {
	t.Parallel()
	pv := packVerifiers{by: []packVerifier{
		{outcomes: map[string]bool{"one.outcome": true}, v: namedVerifier{"first"}},
		{outcomes: map[string]bool{"two.outcome": true}, v: namedVerifier{"second"}},
	}}
	for outcome, want := range map[string]string{"one.outcome": "first", "two.outcome": "second"} {
		got, err := pv.Verify(context.Background(), outcomeverifier.Request{TenantID: "ten_aa", Definition: outcomeverifier.Definition{OutcomeID: outcome}})
		if err != nil || string(got.Reason) != want {
			t.Errorf("%s: verified by %q, %v; want %q", outcome, string(got.Reason), err, want)
		}
	}
	if _, err := pv.Verify(context.Background(), outcomeverifier.Request{TenantID: "ten_aa", Definition: outcomeverifier.Definition{OutcomeID: "other.outcome"}}); !errors.Is(err, ErrOutcomeBinding) {
		t.Errorf("an outcome no served pack defines: %v, want ErrOutcomeBinding", err)
	}
}

func TestEverySettingBuildsOneVerifierForEachServedPackOverTheSetsPacks(t *testing.T) {
	t.Parallel()
	in := wpEnv(wpIn(t, "ten_aa"))
	vi := verifierIn{Parts: in.Parts, Clock: in.Clock, IDs: in.IDs, Pack: in.Pack, Sets: map[string]packset.Set{"ten_aa": realSet(t)}, Effects: map[string]effectread.Source{}}
	packs, err := writePacksOfSets(vi.Sets)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds { // each governed capability is read from a connector
		if d.GovernedWrite != nil {
			vi.Effects[string(d.CapabilityId)] = stubEffects{}
		}
	}
	seams, gaps, err := completeVerifierSeam(vEnv(t, nil), vi, in.Seams)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("gaps %v, err %v", gaps, err)
	}
	port, ok := seams.Verifier.(verifierport.Port)
	if !ok {
		t.Fatalf("verifier %T; want a verifierport.Port", seams.Verifier)
	}
	pv, ok := port.Verifier.(packVerifiers)
	if !ok || len(pv.by) != len(realPacks) {
		t.Fatalf("verifier %T with %d packs; want one verifier for each of the %d served packs", port.Verifier, len(pv.by), len(realPacks))
	}
}

func TestTheGovernedCapabilitiesAreThoseOfEveryServedPackEachWithItsOwnConnectorAndSettleWindow(t *testing.T) {
	t.Parallel()
	sets := map[string]packset.Set{"ten_aa": realSet(t)}
	caps, gap, err := governedCapsFor(Env{}, nil, sets)
	if err != nil || gap {
		t.Fatalf("gap=%v err=%v", gap, err)
	}
	packs, err := writePacksOfSets(sets)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := unionDescriptors(packs)
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, d := range ds {
		if d.GovernedWrite == nil {
			continue
		}
		want++
		c, ok := caps[string(d.CapabilityId)]
		if !ok || c.ConnectorRef != d.AdapterBinding.ConnectorRef || c.Command != d.AdapterBinding.Command || c.SettleWindowSeconds <= 0 {
			t.Errorf("%s: %+v, %v; want its own connector, command and a settle window", d.CapabilityId, c, ok)
		}
	}
	if len(caps) != want || want < 2 {
		t.Errorf("%d governed capabilities read, want %d (more than one pack's)", len(caps), want)
	}
	if _, gap, err := governedCapsFor(Env{}, nil, nil); err != nil || !gap {
		t.Errorf("no pack at all: gap=%v err=%v, want the gap", gap, err)
	}
}

func TestTheGovernedRouteIsOverTheUnionOfTheServedPacksDescriptors(t *testing.T) {
	t.Parallel()
	sets := map[string]packset.Set{"ten_aa": realSet(t)}
	ds, gap, err := governedDescriptors(Env{}, nil, sets)
	if err != nil || gap {
		t.Fatalf("gap=%v err=%v", gap, err)
	}
	governed := map[string]bool{}
	for _, d := range ds {
		if d.GovernedWrite != nil {
			governed[string(d.CapabilityId)] = true
		}
	}
	caps, _, _ := governedCapsFor(Env{}, nil, sets)
	for id := range caps {
		if !governed[id] {
			t.Errorf("%s is governed in a served pack and is not in the route's descriptors", id)
		}
	}
	if len(governed) != len(caps) {
		t.Errorf("%d governed descriptors, %d governed capabilities", len(governed), len(caps))
	}
	if _, gap, err := governedDescriptors(Env{}, nil, nil); err != nil || !gap {
		t.Errorf("no pack at all: gap=%v err=%v, want the gap", gap, err)
	}
}
