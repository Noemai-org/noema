package main

// A1949 (EXE-05; REQ-VER-001, REQ-VER-002; INV-14, AGENT-04): the composition finds the reader of each write by the archetype the pack binds, never by a setting or a constant that names a capability,
// so a pack with other names is served with no change to the core. testdata/third_pack.json is that other pack. SYNTHETIC.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/adapters/synthetic_tushe/targets"
	"github.com/Noemai-org/noema/services/core/evidence/standinsource"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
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

func TestEachPacksReadersAreFoundByArchetypeWhateverThePacksNames(t *testing.T) {
	for name, raw := range map[string][]byte{"the shipped pack": wpPackBytes(t), "a third pack": thirdPack(t)} {
		o, err := newPackOutcomes(raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := o.archetypeReaders(targetReadersOf(&standinsource.RecordSystem{}), nil)
		if err != nil || len(got) != 3 {
			t.Fatalf("%s: %d readers, %v; want one for each of the three kinds that leave a record", name, len(got), err)
		}
		for kind, is := range map[archetype]func(outcomeverifier.TargetReader) bool{
			opensTarget:   func(r outcomeverifier.TargetReader) bool { _, ok := r.(targets.Cases); return ok },
			addsEvidence:  func(r outcomeverifier.TargetReader) bool { _, ok := r.(targets.Attachments); return ok },
			logsReference: func(r outcomeverifier.TargetReader) bool { _, ok := r.(targets.References); return ok },
		} {
			entity, err := o.targetEntityOf(packCap(t, raw, kind))
			if err != nil || !is(got[entity]) {
				t.Errorf("%s: the entity %q of %s is served by %T (%v)", name, entity, kind, got[entity], err)
			}
		}
		routed, err := o.For(context.Background(), "ten_aa", packCap(t, raw, routesTarget))
		opened, err2 := o.For(context.Background(), "ten_aa", packCap(t, raw, opensTarget))
		if err != nil || err2 != nil || !routed.Capability.FollowUp || opened.Capability.FollowUp {
			t.Errorf("%s: follow-up of the route %v, of the opening %v (%v, %v); want only the route's", name, routed.Capability.FollowUp, opened.Capability.FollowUp, err, err2)
		}
	}
}

// composed builds the verifier over the raw packs with settings that name no capability.
func composed(t *testing.T, log *bytes.Buffer, raws ...[]byte) (bool, error) {
	t.Helper()
	env := vEnv(t, nil)
	records, _, err := standinsource.OpenRecords(env.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	in := vIn(t, "ten_aa")
	in.Log = slog.New(slog.NewTextHandler(log, nil))
	v, err := buildVerifier(env, in, records, raws)
	return v != nil, err
}

func TestTheVerifierIsComposedForThePacksServedWithNoSettingThatNamesACapability(t *testing.T) {
	var log bytes.Buffer
	seams, gaps, err := completeVerifierSeam(vEnv(t, nil), vIn(t, "ten_aa"), writePathSeams{})
	if err != nil || len(gaps) != 0 || seams.Verifier == nil {
		t.Fatalf("the shipped pack: verifier %v, gaps %v, err %v", seams.Verifier, gaps, err)
	}
	if built, err := composed(t, &log, wpPackBytes(t), thirdPack(t)); err != nil || !built || log.Len() != 0 {
		t.Fatalf("the third pack beside it: built %v, err %v, log %q", built, err, log.String())
	}
	if built, err := composed(t, &log, thirdPack(t)); err != nil || !built {
		t.Fatalf("the third pack alone: built %v, err %v", built, err)
	}
	// A pack with no action of the kind has no reader of it, and the start says so once: a verification that needs one is refused by the verifier.
	quiet := packWith(t, func(d map[string]any) { d["archetype_bindings"] = d["archetype_bindings"].([]any)[:3] })
	if built, err := composed(t, &log, quiet); err != nil || !built || strings.Count(log.String(), string(logsReference)) != 1 {
		t.Errorf("no logged reference: built %v, err %v, log %q", built, err, log.String())
	}
	o, err := newPackOutcomes(quiet)
	if err != nil {
		t.Fatal(err)
	}
	got, err := o.archetypeReaders(targetReadersOf(&standinsource.RecordSystem{}), nil)
	if _, served := got["noted_ref"]; err != nil || served || len(got) != 2 {
		t.Errorf("readers %v, %v; want none for the entity of the unbound kind", got, err)
	}
}

// Fail closed: one archetype for two capabilities, one capability for two archetypes, a capability with no outcome, an outcome that reads two entities, an entity the pack does not declare and one
// that already has a reader build nothing, and so does a served set with no action that opens a target or adds evidence.
func TestAnAmbiguousOrIncompleteBindingBuildsNoVerifier(t *testing.T) {
	const last = 3 // the LOG_REFERENCE rows of the third pack
	for name, tc := range map[string]struct {
		edit func(map[string]any)
		want error
	}{
		"two capabilities log a reference": {func(d map[string]any) { at(d, "archetype_bindings", 0)["archetype"] = string(logsReference) }, ErrArchetype},
		"one capability is two kinds": {func(d map[string]any) {
			at(d, "archetype_bindings", last)["capability_id"] = at(d, "archetype_bindings", 0)["capability_id"]
		}, ErrArchetype},
		"a binding that names nothing":    {func(d map[string]any) { at(d, "archetype_bindings", last)["capability_id"] = "" }, ErrArchetype},
		"a capability with no outcome":    {func(d map[string]any) { d["outcome_bindings"] = d["outcome_bindings"].([]any)[:last] }, ErrTargetEntity},
		"an outcome that reads no entity": {func(d map[string]any) { at(d, "outcome_definitions", last)["success_predicate"] = "thing == holder" }, ErrTargetEntity},
		"an outcome that reads two": {func(d map[string]any) {
			at(d, "outcome_definitions", last)["success_predicate"] = "exists(noted_ref where noted_ref.subject == thing) and exists(desk_item where desk_item.subject == thing)"
		}, ErrTargetEntity},
		"an entity that has a reader": {func(d map[string]any) {
			at(d, "outcome_definitions", last)["success_predicate"] = "exists(desk_item where desk_item.subject == thing)"
		}, ErrTargetEntity},
		"an entity the pack does not declare": {func(d map[string]any) { d["evidence_descriptors"] = d["evidence_descriptors"].([]any)[:2] }, nil},
		"nothing opens a target":              {func(d map[string]any) { d["archetype_bindings"] = d["archetype_bindings"].([]any)[1:] }, ErrTargetEntity},
		"no kind of action at all":            {func(d map[string]any) { delete(d, "archetype_bindings") }, ErrTargetEntity},
	} {
		built, err := composed(t, &bytes.Buffer{}, packWith(t, tc.edit))
		if built || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
			t.Errorf("%s: built %v, err %v; want nothing built and %v", name, built, err, tc.want)
		}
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
