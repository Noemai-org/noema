package packdoc_test

// EXE-18 (A1857, A1858, A1868, A1883, A1884, A1890; REQ-TRU-010, REQ-EXE-010; INV-05, INV-14): the core refuses at load, itself, a pack whose handoff would carry another write. packcheck
// refuses the same packs in CI; the core does not rely on it. The pack is the neutral SYNTHETIC fixture of pack.v3 with one change made in memory.

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/packdoc"
)

const (
	deliverCap   = "syn.act.deliver"
	evidenceCap  = "syn.act.add_evidence"
	referenceCap = "syn.act.log_reference"
	correctCap   = "syn.act.correct_effect" // a compensating governed write whose pack declares financial NONE
	holdCap      = "syn.act.hold"           // a containment write with an access consequence
)

type doc = map[string]any

func handoffPack(t *testing.T, change func(doc)) []byte {
	t.Helper()
	raw, err := os.ReadFile("../../../../contracts/fixtures/valid/pack.v3/synthetic_handoff.json")
	if err != nil {
		t.Fatal(err)
	}
	var d doc
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	change(d)
	out, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func steps(ids ...string) []any {
	out := []any{}
	for _, id := range ids {
		out = append(out, doc{"capability_id": id})
	}
	return out
}

func capOf(d doc, id string) doc {
	for _, c := range d["capabilities"].([]any) {
		if c.(doc)["capability_id"] == id {
			return c.(doc)
		}
	}
	return nil
}

func handoffIn(d doc) doc { return d["handoff"].(doc) }

// bindTo gives the archetype to another capability and, when steps are named, makes them the handoff's.
func bindTo(d doc, id, kind string, stepIDs ...string) {
	kept := []any{doc{"capability_id": id, "archetype": kind}}
	for _, b := range d["archetype_bindings"].([]any) {
		if b.(doc)["archetype"] != kind {
			kept = append(kept, b)
		}
	}
	d["archetype_bindings"] = kept
	if len(stepIDs) > 0 {
		handoffIn(d)["steps"] = steps(stepIDs...)
	}
}

func TestAPackWithASoundHandoffLoads(t *testing.T) {
	raw := handoffPack(t, func(doc) {})
	if _, _, err := packdoc.DecodeGoverned(raw); err != nil {
		t.Fatalf("a sound handoff was refused: %v", err)
	}
	h, err := packdoc.HandoffOf(raw)
	if err != nil || h == nil {
		t.Fatalf("handoff %v, %v", h, err)
	}
	want := packdoc.Handoff{Steps: []packdoc.HandoffStep{{CapabilityID: deliverCap, Archetype: "DELIVER_HANDOFF"}, {CapabilityID: evidenceCap, Archetype: "APPEND_EVIDENCE"},
		{CapabilityID: referenceCap, Archetype: "LOG_REFERENCE"}}, Console: true, Connector: true, DestinationHasStatus: true, TerminalStatuses: []string{"CLOSED", "RESOLVED"}}
	if !reflect.DeepEqual(*h, want) {
		t.Fatalf("got %+v\nwant %+v", *h, want)
	}
}

func TestAPackWithNoHandoffHasNone(t *testing.T) {
	none := edited(t, func(d map[string]any) { delete(d, "handoff") }) // the shipped pack may declare one (A2047); the next test reads it
	for name, raw := range map[string][]byte{"the shipped pack with none": none, "a version 1 pack": []byte(`{"schema_version":"1.0"}`), "a version 2 pack": []byte(`{"schema_version":"2.0"}`)} {
		if h, err := packdoc.HandoffOf(raw); h != nil || err != nil {
			t.Errorf("%s: %v, %v; want none", name, h, err)
		}
	}
	if h, err := packdoc.HandoffOf([]byte(`{"schema_version":"9.0"}`)); h != nil || !errors.Is(err, packdoc.ErrDecode) {
		t.Errorf("an unknown version: %v, %v; want ErrDecode", h, err)
	}
	if _, _, err := packdoc.DecodeGoverned(realPack(t)); err != nil {
		t.Fatalf("the shipped pack no longer loads: %v", err)
	}
}

// The shipped pack's handoff is exactly what its own file declares: none, or that one (EXE-18, A2040, A2047).
func TestTheShippedPackGivesTheHandoffItsFileDeclares(t *testing.T) {
	var file struct {
		Handoff *struct {
			Steps []struct {
				CapabilityID string `json:"capability_id"`
			} `json:"steps"`
			Destinations     []string `json:"destinations"`
			HasStatus        bool     `json:"destination_has_status"`
			TerminalStatuses []string `json:"terminal_statuses"`
		} `json:"handoff"`
	}
	if err := json.Unmarshal(realPack(t), &file); err != nil {
		t.Fatal(err)
	}
	h, err := packdoc.HandoffOf(realPack(t))
	if err != nil {
		t.Fatal(err)
	}
	if h == nil || file.Handoff == nil {
		if h != nil || file.Handoff != nil {
			t.Fatalf("got %+v; the file declares %+v", h, file.Handoff)
		}
		return
	}
	var gotSteps, wantSteps []string
	for _, s := range h.Steps {
		gotSteps = append(gotSteps, s.CapabilityID)
	}
	for _, s := range file.Handoff.Steps {
		wantSteps = append(wantSteps, s.CapabilityID)
	}
	if !slices.Equal(gotSteps, wantSteps) || h.Console != slices.Contains(file.Handoff.Destinations, "CONSOLE") || h.Connector != slices.Contains(file.Handoff.Destinations, "CONNECTOR") ||
		h.DestinationHasStatus != file.Handoff.HasStatus || !slices.Equal(h.TerminalStatuses, file.Handoff.TerminalStatuses) {
		t.Fatalf("got %+v; the file declares %+v", *h, *file.Handoff)
	}
}

func TestAConsoleOnlyHandoffWithNoStatusLoads(t *testing.T) {
	h, err := packdoc.HandoffOf(handoffPack(t, func(d doc) {
		d["handoff"] = doc{"steps": steps(), "destinations": []any{"CONSOLE"}, "destination_has_status": false}
		delete(d, "archetype_bindings")
	}))
	if err != nil || h == nil || h.Connector || !h.Console || h.DestinationHasStatus || len(h.TerminalStatuses) != 0 || len(h.Steps) != 0 {
		t.Fatalf("got %+v, %v", h, err)
	}
}

type refusedHandoff struct {
	want   string
	change func(doc)
}

// refusedLabels are the packs that label another write a handoff (A1884, A1890).
func refusedLabels() map[string]refusedHandoff {
	setBinding := func(i int, kind string) func(doc) {
		return func(d doc) { d["archetype_bindings"].([]any)[i].(doc)["archetype"] = kind }
	}
	add := func(id, kind string) func(doc) {
		return func(d doc) {
			d["archetype_bindings"] = append(d["archetype_bindings"].([]any), doc{"capability_id": id, "archetype": kind})
		}
	}
	const notPlain = "financial or access"
	return map[string]refusedHandoff{
		"a correction labelled as a handoff step": {"not bound to", func(d doc) { handoffIn(d)["steps"] = steps(deliverCap, correctCap) }},
		"a correction bound to DELIVER_HANDOFF, its side effect": {"side_effect_class", func(d doc) {
			delete(capOf(d, correctCap), "governed_write")
			bindTo(d, correctCap, "DELIVER_HANDOFF", correctCap)
		}},
		"a correction bound to DELIVER_HANDOFF, its governed write": {"governed write", func(d doc) {
			capOf(d, correctCap)["side_effect_class"] = "CREATES_RECORD"
			bindTo(d, correctCap, "DELIVER_HANDOFF", correctCap)
		}},
		"a hold bound to DELIVER_HANDOFF":              {"governed write", func(d doc) { bindTo(d, holdCap, "DELIVER_HANDOFF", holdCap) }},
		"a correction bound with no handoff declared":  {"governed write", func(d doc) { bindTo(d, correctCap, "DELIVER_HANDOFF"); delete(d, "handoff") }},
		"no side effect declared":                      {"side_effect_class", func(d doc) { delete(capOf(d, deliverCap), "side_effect_class") }},
		"a financial consequence":                      {notPlain, func(d doc) { capOf(d, deliverCap)["consequence_profile"].(doc)["financial"] = "LOW" }},
		"an access consequence":                        {notPlain, func(d doc) { capOf(d, deliverCap)["consequence_profile"].(doc)["access"] = "LOW" }},
		"no consequence declared":                      {notPlain, func(d doc) { delete(capOf(d, deliverCap), "consequence_profile") }},
		"a prohibited capability":                      {"prohibited", func(d doc) { capOf(d, deliverCap)["prohibited"] = true }},
		"a step that creates a work item":              {"not bound to", setBinding(1, "CREATE_WORK_ITEM")},
		"a step that routes a work item":               {"not bound to", setBinding(1, "ROUTE_WORK_ITEM")},
		"a governed write as an evidence step":         {"governed write", func(d doc) { bindTo(d, correctCap, "APPEND_EVIDENCE", deliverCap, correctCap) }},
		"a financial consequence on a reference step":  {notPlain, func(d doc) { capOf(d, referenceCap)["consequence_profile"].(doc)["financial"] = "LOW" }},
		"a step the pack does not declare":             {"not declared", func(d doc) { handoffIn(d)["steps"] = steps(deliverCap, "syn.act.none") }},
		"a bound capability the pack does not declare": {"not declared", func(d doc) { delete(d, "handoff"); bindTo(d, "syn.act.none", "DELIVER_HANDOFF") }},
		"a capability declared twice, the second harmless": {"declared twice", func(d doc) {
			var second doc
			b, _ := json.Marshal(capOf(d, holdCap))
			_ = json.Unmarshal(b, &second)
			delete(second, "governed_write")
			second["consequence_profile"].(doc)["access"] = "NONE"
			d["capabilities"] = append(d["capabilities"].([]any), second)
			bindTo(d, holdCap, "DELIVER_HANDOFF", holdCap)
		}},
		"no binding at all":             {"not bound to", func(d doc) { delete(d, "archetype_bindings") }},
		"one capability bound twice":    {"bound twice", add(deliverCap, "CREATE_WORK_ITEM")},
		"two capabilities that deliver": {"bound twice", add(holdCap, "DELIVER_HANDOFF")},
		"no handoff, and the delivery hidden by a second binding": {"bound twice", func(d doc) {
			delete(d, "handoff")
			add(deliverCap, "CREATE_WORK_ITEM")(d)
		}},
		"a 3.0 pack whose delivery is hidden by a second binding": {"minor 3.1", func(d doc) {
			delete(d, "handoff")
			d["schema_version"] = "3.0"
			add(deliverCap, "CREATE_WORK_ITEM")(d)
		}},
	}
}

// refusedShapes are the handoff objects the contract or the cross-rules refuse. The generated types do not hold every rule of the schema, so the core checks them itself.
func refusedShapes() map[string]refusedHandoff {
	set := func(k string, v any) func(doc) { return func(d doc) { handoffIn(d)[k] = v } }
	return map[string]refusedHandoff{
		"a connector with no delivery step":      {"exactly one", set("steps", steps(evidenceCap))},
		"a delivery step with no connector":      {"CONNECTOR is not a destination", set("destinations", []any{"CONSOLE"})},
		"one step twice":                         {"named twice", set("steps", steps(deliverCap, evidenceCap, evidenceCap))},
		"no destination":                         {"destinations", set("destinations", []any{})},
		"one destination twice":                  {"destinations", set("destinations", []any{"CONNECTOR", "CONNECTOR"})},
		"a destination that is a product's name": {"not one of its values", set("destinations", []any{"CONNECTOR", "CHAT_PRODUCT"})},
		"a status and no terminal status":        {"terminal_statuses", func(d doc) { delete(handoffIn(d), "terminal_statuses") }},
		"a status and an empty list":             {"terminal_statuses", set("terminal_statuses", []any{})},
		"an empty terminal status":               {"terminal_statuses", set("terminal_statuses", []any{"CLOSED", ""})},
		"one terminal status twice":              {"terminal_statuses", set("terminal_statuses", []any{"CLOSED", "CLOSED"})},
		"no status and a terminal status":        {"terminal_statuses", set("destination_has_status", false)},
		"no status and an empty list":            {"terminal_statuses", func(d doc) { set("destination_has_status", false)(d); set("terminal_statuses", []any{})(d) }},
		"a handoff in a 3.0 pack": {"minor 3.1", func(d doc) {
			d["schema_version"] = "3.0"
			bindTo(d, deliverCap, "CREATE_WORK_ITEM")
			dropBinding(d, "DELIVER_HANDOFF")
		}},
		"a binding in a 3.0 pack": {"minor 3.1", func(d doc) { d["schema_version"] = "3.0"; delete(d, "handoff") }},
		"a queue":                 {"queue", set("queue", "x")},
	}
}

func dropBinding(d doc, kind string) {
	kept := []any{}
	for _, b := range d["archetype_bindings"].([]any) {
		if b.(doc)["archetype"] != kind {
			kept = append(kept, b)
		}
	}
	d["archetype_bindings"] = kept
}

func TestThePackLoadRefusesAnUnsoundHandoff(t *testing.T) {
	for _, cases := range []map[string]refusedHandoff{refusedLabels(), refusedShapes()} {
		for name, c := range cases {
			t.Run(name, func(t *testing.T) {
				raw := handoffPack(t, c.change)
				loads := map[string]func() error{
					"DecodeGoverned":  func() error { _, _, err := packdoc.DecodeGoverned(raw); return err },
					"AdapterBindings": func() error { _, err := packdoc.AdapterBindings(raw); return err },
					"HandoffOf":       func() error { _, err := packdoc.HandoffOf(raw); return err },
				}
				for load, call := range loads {
					if err := call(); !errors.Is(err, packdoc.ErrDecode) || !strings.Contains(err.Error(), c.want) {
						t.Errorf("%s: got %v, want ErrDecode naming %q", load, err, c.want)
					}
				}
			})
		}
	}
}

func TestThePlainViewHoldsTheHandoffToTheSameRules(t *testing.T) {
	plain := func(change func(doc)) []byte {
		return handoffPack(t, func(d doc) {
			for _, c := range d["capabilities"].([]any) {
				delete(c.(doc), "governed_write")
			}
			change(d)
		})
	}
	if _, err := packdoc.Decode(plain(func(doc) {})); err != nil {
		t.Fatalf("a sound handoff was refused: %v", err)
	}
	_, err := packdoc.Decode(plain(func(d doc) { bindTo(d, correctCap, "DELIVER_HANDOFF", correctCap) }))
	if !errors.Is(err, packdoc.ErrDecode) || errors.Is(err, packdoc.ErrGovernedWrite) || !strings.Contains(err.Error(), "side_effect_class") {
		t.Fatalf("got %v", err)
	}
}
