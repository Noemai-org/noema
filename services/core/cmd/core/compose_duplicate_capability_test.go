package main

// A1779 (the Architect, 22 Dec 2026, interim), A1734 (REQ-EXE-011, REQ-VER-001, REQ-TRU-016; INV-14, INV-16): one test per loader that joins capabilities from more than one pack, pinning which
// of the two duplicate behaviours it has. The strict loaders refuse EVERY duplicate capability across packs, an identical one included, and keep refusing it (A1779: never loosen a check that
// refuses today). The A1734 loader (the union of the capability descriptors) takes an identical descriptor from two packs as one and refuses a different one with an error that names the two
// packs. SYNTHETIC: the twin packs are a served pack's verified members with only the pack id (and, for the different twin, one wording field) changed; the other inputs are placeholders.

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/execution/binding"
	"github.com/Noemai-org/noema/services/core/trust/packset"
)

// dupTwinRef is the pack of the real set the twins copy: it declares capabilities at v3, one of them a governed write.
const dupTwinRef = "acct@1"

// dupMembers is the verified members of one pack of the real set.
func dupMembers(t *testing.T, ref string) map[string][]byte {
	t.Helper()
	set := realSet(t)
	out := map[string][]byte{}
	for _, name := range set.MemberNames(ref) {
		b, _ := set.Member(ref, name)
		out[name] = b
	}
	if len(out) == 0 {
		t.Fatalf("the real set holds no members for %s", ref)
	}
	return out
}

// dupTwin is a copy of members whose pack file has each (old, new) replacement made once; every replacement must change the file.
func dupTwin(t *testing.T, members map[string][]byte, edits ...[2]string) map[string][]byte {
	t.Helper()
	twin := map[string][]byte{}
	for name, b := range members {
		twin[name] = b
	}
	raw := string(members["pack"])
	for _, e := range edits {
		next := strings.Replace(raw, e[0], e[1], 1)
		if next == raw {
			t.Fatalf("the synthetic twin was not made: %q not found", e[0])
		}
		raw = next
	}
	twin["pack"] = []byte(raw)
	return twin
}

var (
	dupRenamed   = [2]string{`"pack_id": "acct"`, `"pack_id": "syn_twin"`}
	dupReworded  = [2]string{`"business_meaning": "`, `"business_meaning": "SYNTHETIC variant: `}
	dupTwinSetOf = func(t *testing.T, twin map[string][]byte) map[string]packset.Set {
		t.Helper()
		return map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{dupTwinRef: dupMembers(t, dupTwinRef), "syn_twin@1": twin})}
	}
)

// A1734 (unionDescriptors): an identical descriptor from two packs is one, a different one is refused, and the refusal names the two packs.
func TestA1779TheUnionOfDescriptorsTakesAnIdenticalDuplicateOnceAndRefusesADifferentOneNamingBothPacks(t *testing.T) {
	alone, err := writePacksOfSets(map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{dupTwinRef: dupMembers(t, dupTwinRef)})})
	if err != nil || len(alone) != 1 {
		t.Fatalf("%d packs, %v", len(alone), err)
	}
	want, err := unionDescriptors(alone)
	if err != nil || len(want) == 0 {
		t.Fatalf("%d descriptors, %v", len(want), err)
	}

	same, err := writePacksOfSets(dupTwinSetOf(t, dupTwin(t, dupMembers(t, dupTwinRef), dupRenamed)))
	if err != nil || len(same) != 2 {
		t.Fatalf("the identical twin: %d packs, %v; want 2", len(same), err)
	}
	got, err := unionDescriptors(same)
	if err != nil || len(got) != len(want) {
		t.Fatalf("two packs with identical descriptors: %d descriptors, %v; want %d (A1734: identical is a no-op)", len(got), err, len(want))
	}

	differ, err := writePacksOfSets(dupTwinSetOf(t, dupTwin(t, dupMembers(t, dupTwinRef), dupRenamed, dupReworded)))
	if err != nil || len(differ) != 2 {
		t.Fatalf("the different twin: %d packs, %v; want 2", len(differ), err)
	}
	_, err = unionDescriptors(differ)
	if !errors.Is(err, errWritePackConflict) {
		t.Fatalf("two packs with a different descriptor for one capability: %v; want errWritePackConflict (A1734)", err)
	}
	for _, p := range differ {
		if !strings.Contains(err.Error(), p.Ref()) {
			t.Errorf("the refusal %q does not name the pack %q (A1734: the error names the two packs)", err, p.Ref())
		}
	}
}

// Strict (governedCapsFor): a governed capability two served packs declare is refused, even when the two declarations are identical.
func TestA1779TheGovernedCapabilitiesRefuseAnIdenticalDuplicateAcrossPacks(t *testing.T) {
	sets := dupTwinSetOf(t, dupTwin(t, dupMembers(t, dupTwinRef), dupRenamed))
	if _, _, err := governedCapsFor(Env{}, nil, sets); !errors.Is(err, errWritePackConflict) {
		t.Fatalf("an identical governed capability in two packs: %v; want errWritePackConflict (A1779: the strict loader keeps refusing every duplicate)", err)
	}
}

// Strict (newServedOutcomes): an outcome binding two served packs give is refused, even when the two are identical.
func TestA1779TheServedOutcomesRefuseAnIdenticalDuplicateAcrossPacks(t *testing.T) {
	twin := dupTwin(t, dupMembers(t, dupTwinRef), dupRenamed)
	if _, err := newServedOutcomes([][]byte{dupMembers(t, dupTwinRef)["pack"], twin["pack"]}); !errors.Is(err, errServedOutcomes) {
		t.Fatalf("an identical outcome binding in two packs: %v; want errServedOutcomes (A1779)", err)
	}
	// The identical twin also defines the same outcome, which the loader refuses on its own; a twin whose outcome is renamed everywhere in its pack file binds the same capability to another
	// outcome, so only the capability check can refuse it.
	var doc struct {
		Bindings []struct {
			OutcomeID string `json:"outcome_id"`
		} `json:"outcome_bindings"`
	}
	if err := json.Unmarshal(twin["pack"], &doc); err != nil || len(doc.Bindings) == 0 {
		t.Fatalf("the twin's outcome bindings: %v", err)
	}
	renamed := []byte(strings.ReplaceAll(string(twin["pack"]), `"`+doc.Bindings[0].OutcomeID+`"`, `"syn.outcome.renamed"`))
	if _, err := newPackOutcomes(renamed); err != nil {
		t.Fatalf("the renamed twin alone: %v", err)
	}
	if _, err := newServedOutcomes([][]byte{dupMembers(t, dupTwinRef)["pack"], renamed}); !errors.Is(err, errServedOutcomes) {
		t.Fatalf("one capability bound by two packs to different outcomes: %v; want errServedOutcomes (A1779)", err)
	}
}

// Strict (stepParamPolicyFromPacks): a capability two packs bind is refused, even when the two bindings are identical.
func TestA1779TheStepParamPolicyRefusesAnIdenticalDuplicateAcrossPacks(t *testing.T) {
	one := []byte(`{"outcome_bindings":[{"capability_id":"syn.cap.a","variables":{},"disclosure":{}}]}`)
	if _, err := stepParamPolicyFromPacks([][]byte{one}); err != nil {
		t.Fatalf("one pack alone: %v", err)
	}
	if _, err := stepParamPolicyFromPacks([][]byte{one, one}); err == nil {
		t.Fatal("an identical binding in two packs was accepted; want a refusal (A1779: the strict loader keeps refusing every duplicate)")
	}
}

// Strict (routePlans): a capability two packs declare is refused, even with the same plan source.
func TestA1779ThePlanRouteRefusesAnIdenticalDuplicateAcrossPacks(t *testing.T) {
	src := namedPlans{"syn"}
	if _, err := routePlans([]packPlans{{caps: []string{"syn.cap.a"}, src: src}, {caps: []string{"syn.cap.a"}, src: src}}); !errors.Is(err, errWritePackConflict) {
		t.Fatalf("an identical capability in two packs: %v; want errWritePackConflict (A1779)", err)
	}
}

// Strict (newPackRouter): a capability two packs of one tenant declare is refused, even when the two packs are identical but for their ref.
func TestA1779ThePackRouterRefusesAnIdenticalDuplicateInOneTenant(t *testing.T) {
	syn := map[string][]byte{"pack": []byte(`{"schema_version":"2.0","capabilities":[{"capability_id":"syn.cap.a"}],"intent_nodes":[]}`)}
	sets := map[string]packset.Set{"ten_aa": routeSet(t, map[string]map[string][]byte{"syn_a@1": syn, "syn_b@1": syn})}
	if _, err := newPackRouter(sets); !errors.Is(err, errPackRouteAmbiguous) {
		t.Fatalf("an identical capability in two packs of one tenant: %v; want errPackRouteAmbiguous (A1779)", err)
	}
}

// Strict (binding.New, which the write dispatcher builds from the union): an identical descriptor given twice is refused; the union gives each capability once.
func TestA1779TheBindingTableRefusesAnIdenticalDuplicate(t *testing.T) {
	d := binding.Descriptor{CapabilityID: "syn.cap.a", ConnectorRef: "syn.connector", Operation: "syn.op"}
	if _, err := binding.New([]binding.Descriptor{d}); err != nil {
		t.Fatalf("one descriptor: %v", err)
	}
	if _, err := binding.New([]binding.Descriptor{d, d}); err == nil {
		t.Fatal("an identical descriptor twice was accepted; want a refusal (A1779)")
	}
}
