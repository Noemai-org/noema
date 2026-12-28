package main

// A1949 (EXE-05; REQ-VER-001, REQ-VER-002; INV-14, AGENT-04): the composition finds an action by the archetype the pack binds, never by a setting or a constant that names a capability,
// so a pack with other names is served with no change to the core. testdata/third_pack.json is that other pack. SYNTHETIC.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/evidence/effectread"
)

func thirdPack(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "third_pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// packWith is the third pack with one edit.
func packWith(t *testing.T, edit func(map[string]any)) []byte {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(thirdPack(t), &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	raw, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func at(doc map[string]any, member string, i int) map[string]any {
	return doc[member].([]any)[i].(map[string]any)
}

// packCap is the capability the pack binds to the archetype.
func packCap(t *testing.T, raw []byte, kind archetype) string {
	t.Helper()
	a, err := archetypesOf(raw)
	if err != nil || a[kind] == "" {
		t.Fatalf("the pack binds no capability to %s: %v %v", kind, a, err)
	}
	return a[kind]
}

func TestEachPacksActionsAreFoundByArchetypeWhateverThePacksNames(t *testing.T) {
	for name, raw := range map[string][]byte{"the fixture pack with work items": workItemsPackBytes(t), "a third pack": thirdPack(t)} {
		o, err := newPackOutcomes(raw)
		if err != nil {
			t.Fatal(err)
		}
		opens, attaches := entityOf(t, o, packCap(t, raw, opensTarget)), entityOf(t, o, packCap(t, raw, addsEvidence))
		if opens == attaches || entityOf(t, o, packCap(t, raw, routesTarget)) != opens {
			t.Errorf("%s: opening reads %q, adding evidence %q; want two entities, and the route on the opened one", name, opens, attaches)
		}
		for kind, want := range map[archetype]bool{opensTarget: false, routesTarget: true, addsEvidence: false} {
			got, err := o.For(context.Background(), "ten_aa", packCap(t, raw, kind))
			if err != nil || got.Capability.FollowUp != want {
				t.Errorf("%s: %s is a follow-up: %v (%v); want %v, only the route's", name, kind, got.Capability.FollowUp, err, want)
			}
		}
	}
	if a, err := archetypesOf(wpPackBytes(t)); err != nil || len(a) != 0 {
		t.Errorf("the shipped pack binds %v, %v; want no work item of any kind (A2309)", a, err)
	}
}

func entityOf(t *testing.T, o *packOutcomes, capability string) string {
	t.Helper()
	e, err := o.targetEntityOf(capability)
	if err != nil {
		t.Fatalf("the outcome of %s: %v", capability, err)
	}
	return e
}

// thirdEffects is one connector that reads the effect of every capability the third pack binds an outcome to.
func thirdEffects() map[string]effectread.Source {
	out := map[string]effectread.Source{}
	for _, c := range []string{"third.cap.open", "third.cap.pass_on", "third.cap.attach", "third.cap.note_ref"} {
		out[c] = effectread.StubSource{}
	}
	return out
}

// composed builds the verifier over the raw packs with settings that name no capability.
func composed(t *testing.T, effects map[string]effectread.Source, raws ...[]byte) (bool, error) {
	t.Helper()
	in := vIn(t, "ten_aa")
	in.Effects = effects
	v, err := buildVerifier(vEnv(t, nil), in, raws)
	return v != nil, err
}

func TestTheVerifierIsComposedForThePacksServedWithNoSettingThatNamesACapability(t *testing.T) {
	seams, gaps, err := completeVerifierSeam(vEnv(t, nil), vIn(t, "ten_aa"), writePathSeams{})
	if err != nil || len(gaps) != 0 || seams.Verifier == nil {
		t.Fatalf("the shipped pack: verifier %v, gaps %v, err %v", seams.Verifier, gaps, err)
	}
	both := thirdEffects()
	for id, src := range shippedEffects(t) {
		both[id] = src
	}
	if built, err := composed(t, both, wpPackBytes(t), thirdPack(t)); err != nil || !built {
		t.Fatalf("the third pack beside it: built %v, err %v", built, err)
	}
	if built, err := composed(t, thirdEffects(), thirdPack(t)); err != nil || !built {
		t.Fatalf("the third pack alone: built %v, err %v", built, err)
	}
	// A pack none of whose writes has a connector has no verifier of its own, and a composition where no pack has one is refused: a write nobody can read back is never verified as done (INV-04).
	if built, err := composed(t, shippedEffects(t), wpPackBytes(t), thirdPack(t)); err != nil || !built {
		t.Errorf("the third pack with no connector beside the shipped one: built %v, err %v", built, err)
	}
	if built, err := composed(t, shippedEffects(t), thirdPack(t)); err == nil || built {
		t.Errorf("only a pack with no connector: built %v, err %v; want no verifier and an error", built, err)
	}
}

// Fail closed: one archetype for two capabilities, one capability for two archetypes, a capability with no outcome, an outcome that reads two entities or none, an entity the pack does not declare and
// one that two connectors would read build nothing.
func TestAnAmbiguousOrIncompleteBindingBuildsNoVerifier(t *testing.T) {
	const last = 3 // the LOG_REFERENCE rows of the third pack
	for name, tc := range map[string]struct {
		edit func(map[string]any)
		want error
	}{
		"two capabilities are one kind": {func(d map[string]any) {
			at(d, "archetype_bindings", 0)["archetype"] = at(d, "archetype_bindings", last)["archetype"]
		}, ErrArchetype},
		"one capability is two kinds": {func(d map[string]any) {
			at(d, "archetype_bindings", last)["capability_id"] = at(d, "archetype_bindings", 0)["capability_id"]
		}, ErrArchetype},
		"a binding that names nothing":    {func(d map[string]any) { at(d, "archetype_bindings", last)["capability_id"] = "" }, ErrArchetype},
		"an outcome that reads no entity": {func(d map[string]any) { at(d, "outcome_definitions", last)["success_predicate"] = "thing == holder" }, ErrTargetEntity},
		"an outcome that reads two": {func(d map[string]any) {
			at(d, "outcome_definitions", last)["success_predicate"] = "exists(noted_ref where noted_ref.subject == thing) and exists(desk_item where desk_item.subject == thing)"
		}, ErrTargetEntity},
		"an entity the pack does not declare": {func(d map[string]any) { d["evidence_descriptors"] = d["evidence_descriptors"].([]any)[:2] }, nil},
	} {
		built, err := composed(t, thirdEffects(), packWith(t, tc.edit))
		if built || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: built %v, err %v; want nothing built and %v", name, built, err, tc.want)
		}
	}
	twice := thirdEffects()
	twice["third.cap.pass_on"] = stubEffects{} // the opened target is read through one connector and the route's through another
	if built, err := composed(t, twice, thirdPack(t)); built || err == nil {
		t.Errorf("two connectors for one entity: built %v, err %v; want nothing built", built, err)
	}
	unbound, err := newPackOutcomes(packWith(t, func(d map[string]any) { d["outcome_bindings"] = d["outcome_bindings"].([]any)[:last] }))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := unbound.effectReaders(thirdEffects()); !errors.Is(err, ErrTargetEntity) {
		t.Errorf("a capability with no outcome: readers %v, %v; want ErrTargetEntity", got, err)
	}
}

// A1949: no setting of the composition names a capability, and no code of it names one by hand.
func TestNoSettingNamesACapability(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`NOEMA_[A-Z_]*CAPABILITY`)
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if m := named.Find(raw); m != nil {
			t.Errorf("%s reads the setting %s", f, m)
		}
	}
}
