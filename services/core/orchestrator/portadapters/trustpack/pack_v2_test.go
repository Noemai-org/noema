package trustpack_test

// STM-01 (A1046, A943, A984; REQ-CAP-006, REQ-STM-001; INV-14, INV-16, INV-31): a pack.v2 is loaded into the verified pack. The pack gives its descriptors at capability-descriptor.v3, with
// `governed_write` and `adapter_binding` as the pack wrote them, and every accessor of a pack.v1 answers for it. A pack of any other major is refused whole. The fixtures are the
// committed contract fixtures, which are SYNTHETIC.

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trustpack"
)

// governedID is the capability of the real pack that the upgrade makes a governed write.
const governedID = "fin.cap.create_escalation_case"

// upgradedFiles is the real synthetic pack written as a pack.v2: schema_version 2.0, every `revalidation_reads` entry as the v3 object, and `governed_write` and `adapter_binding` on
// governedID, with the action graph files as the pack names them.
func upgradedFiles(t testing.TB) map[string][]byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(packsDir(), packFileName))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	files[packFileName] = edit(t, raw, func(m map[string]any) {
		m["schema_version"] = "2.0"
		for _, c := range m["capabilities"].([]any) {
			cap := c.(map[string]any)
			if reads, ok := cap["revalidation_reads"].([]any); ok {
				objs := make([]any, len(reads))
				for i, r := range reads {
					objs[i] = map[string]any{"name": r, "comparison": "EQUALS_GRANT"}
				}
				cap["revalidation_reads"] = objs
			}
			if cap["capability_id"] == governedID {
				cap["governed_write"] = map[string]any{"archetype": "GUARDED_UPDATE", "slot_key": map[string]any{"family": "fin.slot.case", "subject": "subject_resource"},
					"min_connector_tier": "C", "blind_spot": "A change made outside this system between our read and our write is caught only by the version check."}
				cap["adapter_binding"] = map[string]any{"connector_ref": "con_synthetic", "command": "create_case", "param_map": map[string]any{"reason": "reason_code"}}
			}
		}
		if graphs, ok := m["action_graph_files"].([]any); ok {
			for _, f := range graphs {
				g, err := os.ReadFile(filepath.Join(packsDir(), f.(string)))
				if err != nil {
					t.Fatal(err)
				}
				files[f.(string)] = g
			}
		}
	})
	return files
}

func loadV2(t testing.TB) *trustpack.Pack {
	t.Helper()
	return mustLoadFiles(t, upgradedFiles(t))
}

func TestAPackV2LoadsAndGivesItsDescriptorsAtV3WithTheGovernedWriteMember(t *testing.T) {
	p := loadV2(t)
	ds, ok := p.DescriptorsV3()
	if !ok || len(ds) != 20 {
		t.Fatalf("descriptors %d, ok %v; want the pack's twenty descriptors", len(ds), ok)
	}
	governed := 0
	for _, d := range ds {
		if d.GovernedWrite != nil {
			governed++
			if string(d.CapabilityId) != governedID || d.AdapterBinding == nil || d.AdapterBinding.Command != "create_case" {
				t.Errorf("%s declares governed_write or an adapter binding the upgrade did not give it", d.CapabilityId)
			}
		}
	}
	if governed != 1 {
		t.Errorf("%d descriptors declare governed_write, want 1", governed)
	}
	reg, err := p.Registry()
	if err != nil || !reg.Registered(governedID) || !reg.Registered("fin.cap.lookup_transaction") {
		t.Fatalf("registry %v, %v; want the v2 pack's capabilities registered", reg, err)
	}
	if p.Ref() == "" {
		t.Error("the pack has no reference")
	}
}

func TestAPackV1GivesNoV3DescriptorsAndAPackV2AnswersEveryAccessor(t *testing.T) {
	if _, ok := loadReal(t).DescriptorsV3(); ok {
		t.Error("a pack.v1 gave descriptors at v3")
	}
	p := loadV2(t)
	if _, err := p.ConfirmationRequirements(); err != nil {
		t.Errorf("ConfirmationRequirements of a pack.v2: %v", err)
	}
	if _, err := p.NodePlans(); err != nil {
		t.Errorf("NodePlans of a pack.v2: %v", err)
	}
	if _, err := p.HandoffRoutes(); err != nil {
		t.Errorf("HandoffRoutes of a pack.v2: %v", err)
	}
}

func TestTheDescriptorsOfAPackV2AreACopy(t *testing.T) {
	p := loadV2(t)
	a, _ := p.DescriptorsV3()
	a[0].BusinessMeaning = "changed by the caller"
	a[0].GovernedWrite = nil
	b, _ := p.DescriptorsV3()
	if b[0].BusinessMeaning == "changed by the caller" {
		t.Error("the caller changed the pack's descriptor")
	}
}

func TestAPackOfAnyOtherMajorIsRefusedWhole(t *testing.T) {
	files := upgradedFiles(t)
	for _, v := range []string{"3.0", "0.9", "", "2", "two"} {
		files[packFileName] = edit(t, files[packFileName], func(m map[string]any) { m["schema_version"] = v })
		if p, err := loadFiles(t, files); !errors.Is(err, trustpack.ErrPack) || p != nil {
			t.Errorf("schema_version %q: %v, %v; want a nil pack and ErrPack", v, p, err)
		}
	}
}

// A1046: the intent nodes and trust profiles of verified bytes are read at either major, for the composition that builds the Evidence adapter from the bytes.
func TestTheIntentNodesAndProfilesOfVerifiedBytesAreReadAtEitherMajor(t *testing.T) {
	v1, err := os.ReadFile(filepath.Join(packsDir(), packFileName))
	if err != nil {
		t.Fatal(err)
	}
	v2 := upgradedFiles(t)[packFileName]
	n1, p1, err1 := trustpack.NodesAndProfiles(v1)
	n2, p2, err2 := trustpack.NodesAndProfiles(v2)
	if err1 != nil || err2 != nil || len(n1) == 0 || len(p1) == 0 || len(n1) != len(n2) || len(p1) != len(p2) {
		t.Fatalf("v1 %d nodes %d profiles (%v), v2 %d nodes %d profiles (%v); want the same non-empty sets", len(n1), len(p1), err1, len(n2), len(p2), err2)
	}
	if _, _, err := trustpack.NodesAndProfiles([]byte(`{"schema_version": "3.0"}`)); !errors.Is(err, trustpack.ErrPack) {
		t.Errorf("a pack of another major gave %v, want ErrPack", err)
	}
}
