package packdoc_test

// PCK-07 (A1049, AGENT-15; INV-14): a pack is read at the version it declares, and nothing the core's view cannot carry is silently dropped. The real pack is the shipped fintech one.

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

func realPack(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// edited is the real pack without its governed writes (the plain view cannot carry them; DecodeGoverned is tested below) and with one change made to its decoded form.
func edited(t *testing.T, change func(map[string]any)) []byte {
	t.Helper()
	var d map[string]any
	if err := json.Unmarshal(realPack(t), &d); err != nil {
		t.Fatal(err)
	}
	for _, c := range d["capabilities"].([]any) {
		delete(c.(map[string]any), "governed_write")
	}
	change(d)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func firstWithReads(d map[string]any) map[string]any {
	for _, c := range d["capabilities"].([]any) {
		if r, ok := c.(map[string]any)["revalidation_reads"].([]any); ok && len(r) > 0 {
			return c.(map[string]any)
		}
	}
	return nil
}

func TestTheRealPackIsVersion3AndGivesTheView(t *testing.T) {
	var head struct {
		SchemaVersion string `json:"schema_version"`
	}
	if err := json.Unmarshal(realPack(t), &head); err != nil || !strings.HasPrefix(head.SchemaVersion, "3.") {
		t.Fatalf("schema_version %q, %v", head.SchemaVersion, err)
	}
	doc, err := packdoc.Decode(edited(t, func(map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Capabilities) == 0 || len(doc.IntentNodes) == 0 || len(doc.TrustProfiles) == 0 {
		t.Fatalf("the view lost members: %d capabilities, %d nodes, %d profiles", len(doc.Capabilities), len(doc.IntentNodes), len(doc.TrustProfiles))
	}
	var names int
	for _, c := range doc.Capabilities {
		if c.RevalidationReads != nil {
			names += len(*c.RevalidationReads)
		}
	}
	if names == 0 {
		t.Fatal("no revalidation read reached the view")
	}
}

func TestAMemberTheViewCannotCarryRefusesThePack(t *testing.T) {
	cases := map[string]func(map[string]any){
		"another comparison": func(d map[string]any) {
			firstWithReads(d)["revalidation_reads"].([]any)[0].(map[string]any)["comparison"] = "IN_SET"
		},
		"an unknown member":  func(d map[string]any) { d["surprise"] = true },
		"an unknown version": func(d map[string]any) { d["schema_version"] = "9.0" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := packdoc.Decode(edited(t, change)); !errors.Is(err, packdoc.ErrDecode) {
				t.Fatalf("got %v, want ErrDecode", err)
			}
		})
	}
	t.Run("data after the end", func(t *testing.T) {
		if _, err := packdoc.Decode(append(edited(t, func(map[string]any) {}), []byte(" {}")...)); !errors.Is(err, packdoc.ErrDecode) {
			t.Fatalf("got %v, want ErrDecode", err)
		}
	})
}

// governedWrite is a pack.v3 governed write, as the contract has it. SYNTHETIC: every value is a placeholder.
const governedWrite = `{"archetype":"GUARDED_UPDATE","slot_key":{"family":"x.slot.a","subject":"subject_ref"},"min_connector_tier":"B","blind_spot":"SYNTHETIC placeholder"}`

// TRU-19, EXP-07 (#1495; INV-16): a governed write is the one refusal of the view a caller can tell apart (ErrGovernedWrite), and it is still an ErrDecode. Every other refusal is not
// ErrGovernedWrite, so a caller that leaves a governed-write pack to another reader cannot leave a broken pack there too.
func TestAGovernedWriteIsTheOneRefusalACallerCanTellApart(t *testing.T) {
	governed := edited(t, func(d map[string]any) {
		var gw map[string]any
		if err := json.Unmarshal([]byte(governedWrite), &gw); err != nil {
			t.Fatal(err)
		}
		d["capabilities"].([]any)[0].(map[string]any)["governed_write"] = gw
	})
	_, err := packdoc.Decode(governed)
	if !errors.Is(err, packdoc.ErrGovernedWrite) || !errors.Is(err, packdoc.ErrDecode) {
		t.Fatalf("a governed write: got %v, want ErrGovernedWrite and ErrDecode", err)
	}
	others := map[string][]byte{
		"another comparison": edited(t, func(d map[string]any) {
			firstWithReads(d)["revalidation_reads"].([]any)[0].(map[string]any)["comparison"] = "IN_SET"
		}),
		"an unknown version": edited(t, func(d map[string]any) { d["schema_version"] = "9.0" }),
		"not a pack":         []byte(`{"not":"a pack"}`),
	}
	for name, raw := range others {
		if _, err := packdoc.Decode(raw); !errors.Is(err, packdoc.ErrDecode) || errors.Is(err, packdoc.ErrGovernedWrite) {
			t.Fatalf("%s: got %v, want ErrDecode and not ErrGovernedWrite", name, err)
		}
	}
	if _, err := packdoc.Decode(edited(t, func(map[string]any) {})); err != nil {
		t.Fatalf("the real pack without its governed writes: %v", err)
	}
	if _, err := packdoc.Decode(realPack(t)); !errors.Is(err, packdoc.ErrGovernedWrite) {
		t.Fatalf("the real pack declares governed writes: got %v, want ErrGovernedWrite", err)
	}
}

// A1230, A869 (capability-descriptor.v3): a pack.v3 capability may carry an adapter_binding; the view reads the pack and keeps its other members, and the binding itself is read from the
// pack's own bytes by whoever dispatches (`AdapterBindings`), never dropped without a trace. A binding the contract does not allow is still refused.
func TestAV3AdapterBindingIsKeptNotRefused(t *testing.T) {
	bound := edited(t, func(d map[string]any) {
		c := d["capabilities"].([]any)[0].(map[string]any)
		c["adapter_binding"] = map[string]any{"connector_ref": "x.system", "command": "do_it", "param_map": map[string]any{"a": "b"}}
	})
	view, err := packdoc.Decode(bound)
	if err != nil {
		t.Fatalf("a v3 capability with an adapter binding: %v, want it read", err)
	}
	if len(view.Capabilities) == 0 {
		t.Fatal("the view lost its capabilities")
	}
	// The real pack carries its own bindings (EXE-16, A1229); the edit adds one on top of them and drops none.
	base, err := packdoc.AdapterBindings(realPack(t))
	if err != nil {
		t.Fatalf("the real pack's bindings: %v", err)
	}
	got, err := packdoc.AdapterBindings(bound)
	if err != nil || len(got) != len(base)+1 {
		t.Fatalf("bindings %v, %v; want the real pack's %d and the one added", got, err, len(base))
	}
	// Pinned here, not read back from the same function: the real pack's case bindings (A1229), by command, with their parameter maps. The neutrality guard (INV-14) keeps
	// the pack's own ids out of core test files, so the pin is by command and parameter map, and the connector is only required to be the same for both.
	pinned := map[string]map[string]string{
		"create_case": {"created_by_intent": "created_by_intent", "epoch": "epoch", "owner_queue": "owner_queue", "priority": "priority", "reason_code": "reason_code", "transaction_ref": "transaction_ref"},
		"route_case":  {"case_id": "case_id", "owner_queue": "owner_queue", "reason_code": "reason_code"}, // the route acts on the plan case_id (A1315)
		// The evidence write's binding (UND-15, A1229 and A1316 on this branch): a third case binding, on the same connector.
		"append_evidence": {"case_id": "case_id", "payload": "payload", "reason_code": "reason_code"},
	}
	// The three governed writes (GW1, A1320, A1333) are the pack's other bindings: on one other connector, each to a command named as its capability's last word, with its parameters passed
	// through under their own names. The neutrality guard (INV-14) keeps the pack's own words out of core test files, so they are pinned by shape and by count.
	seen, seenGoverned, connector, governedConnector := 0, 0, "", ""
	for id, b := range got {
		if _, ok := base[id]; !ok {
			continue
		}
		if want, ok := pinned[b.Command]; ok {
			if !maps.Equal(b.ParamMap, want) || b.ConnectorRef == "" || (connector != "" && b.ConnectorRef != connector) || b.ConnectorRef == governedConnector {
				t.Errorf("binding %q = %+v is not one of the pinned case bindings on one connector", id, b)
				continue
			}
			connector = b.ConnectorRef
			seen++
			continue
		}
		identity := len(b.ParamMap) > 0 && strings.HasSuffix(id, "."+b.Command)
		for k, v := range b.ParamMap {
			identity = identity && k == v
		}
		if !identity || b.ConnectorRef == "" || b.ConnectorRef == connector || (governedConnector != "" && b.ConnectorRef != governedConnector) {
			t.Errorf("binding %q = %+v is not one of the governed bindings on one connector", id, b)
			continue
		}
		governedConnector = b.ConnectorRef
		seenGoverned++
	}
	if seen != len(pinned) || seenGoverned != 3 {
		t.Errorf("pinned bindings found = %d case, %d governed, want %d and 3", seen, seenGoverned, len(pinned))
	}
	added := 0
	for id, b := range got {
		if _, ok := base[id]; ok {
			continue
		}
		added++
		if id == "" || b.ConnectorRef != "x.system" || b.Command != "do_it" || b.ParamMap["a"] != "b" {
			t.Errorf("binding %q = %+v", id, b)
		}
	}
	if added != 1 {
		t.Errorf("added bindings = %d, want 1", added)
	}
	bad := edited(t, func(d map[string]any) {
		d["capabilities"].([]any)[0].(map[string]any)["adapter_binding"] = map[string]any{"connector_ref": "x.system"}
	})
	if _, err := packdoc.Decode(bad); !errors.Is(err, packdoc.ErrDecode) {
		t.Errorf("an incomplete binding: got %v, want ErrDecode", err)
	}
}

// GW1 (A1320; REQ-CAP-006, REQ-TRU-014; INV-31, INV-34): the caller that opted in gets the view of a governed pack and the ids of its governed capabilities; the plain Decode keeps refusing.
func TestDecodeGovernedGivesTheViewAndTheIdsOfTheGovernedCapabilities(t *testing.T) {
	doc, ids, err := packdoc.DecodeGoverned(realPack(t))
	if err != nil {
		t.Fatalf("the real pack: %v", err)
	}
	if len(ids) != 3 || len(doc.Capabilities) == 0 {
		t.Fatalf("%d governed ids %v, %d capabilities; want three governed capabilities", len(ids), ids, len(doc.Capabilities))
	}
	if _, err := packdoc.Decode(realPack(t)); !errors.Is(err, packdoc.ErrGovernedWrite) {
		t.Fatalf("Decode of a governed pack: got %v, want ErrGovernedWrite", err)
	}
	_, none, err := packdoc.DecodeGoverned(edited(t, func(map[string]any) {}))
	if err != nil || len(none) != 0 {
		t.Fatalf("a pack with no governed write: ids %v, err %v", none, err)
	}
	for name, raw := range map[string][]byte{
		"an unknown member": edited(t, func(d map[string]any) { d["surprise"] = true }),
		"not a pack":        []byte(`{"not":"a pack"}`),
	} {
		if _, _, err := packdoc.DecodeGoverned(raw); !errors.Is(err, packdoc.ErrDecode) {
			t.Fatalf("%s: got %v, want ErrDecode", name, err)
		}
	}
}

// A1396 (GW1; REQ-INT-001; INV-14, AGENT-15): a slot the pack resolves from what the principal holds reads in the view like any other slot. The view carries no candidate resolution, so the
// word is not carried; the member is read from the pack's own bytes by whoever resolves it.
func TestASlotResolvedFromWhatThePrincipalHoldsIsInTheViewWithNoResolution(t *testing.T) {
	raw := edited(t, func(d map[string]any) {
		node := d["intent_nodes"].([]any)[0].(map[string]any)
		for _, s := range node["slots"].([]any) {
			if slot := s.(map[string]any); slot["resolution"] == "candidate_search" {
				slot["resolution"] = "principal_held"
			}
		}
	})
	doc, err := packdoc.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range doc.IntentNodes[0].Slots {
		if s.Resolution != nil {
			t.Errorf("slot %q carries resolution %q in the view, want none", s.Name, *s.Resolution)
		}
	}
	if len(doc.IntentNodes[0].Slots) == 0 {
		t.Fatal("the node lost its slots")
	}
}

// AMB-03 (AGENT-15): the filler words of an answer are not in the core's view of a pack, and a pack that has them reads like one that has none; whoever matches words reads them from the pack's own bytes.
func TestAMB03ThePackWithFillerWordsGivesTheSameView(t *testing.T) {
	plain, err := packdoc.Decode(edited(t, func(map[string]any) {}))
	if err != nil {
		t.Fatal(err)
	}
	worded, err := packdoc.Decode(edited(t, func(d map[string]any) {
		for _, n := range d["intent_nodes"].([]any) {
			if dis, ok := n.(map[string]any)["disambiguation"].(map[string]any); ok {
				dis["answer_words"] = []string{"the", "one"}
				dis["display_template_fallback"] = dis["display_template"]
			}
		}
	}))
	if err != nil {
		t.Fatalf("a pack with filler words: %v", err)
	}
	if !reflect.DeepEqual(plain, worded) {
		t.Error("the filler words changed the view")
	}
}
