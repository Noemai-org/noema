package interpreter_test

// GW1, ruling A1396 (REQ-INT-001, REQ-TRU-003; INV-02, INV-12, INV-14, INV-19; AGENT-09): a slot the pack says Trust resolves from what the principal holds is never the model's. Exactly one
// held subject resolves it, the intent is saved with that subject; none or several leave it unresolved; a list that cannot be read stops the turn. The pack's data names the slot and its
// kind; this package names neither. SYNTHETIC data.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/understanding"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

// heldView is a pack view in which every node's `subject_resource` slot is held, of kind vert.thing.
type heldView struct{ node understanding.Node }

func (heldView) Ref() (string, string) { return "vert", "1.0.0" }
func (h heldView) Node(string) (understanding.Node, bool) {
	return h.node, true
}

type spyHeld struct {
	refs        []string
	err         error
	tenant, who string
	kinds       []string
}

func (s *spyHeld) Held(_ context.Context, tenantID, principalID, kind string) ([]string, error) {
	s.tenant, s.who, s.kinds = tenantID, principalID, append(s.kinds, kind)
	return s.refs, s.err
}

func heldWorld(t *testing.T, held *spyHeld, node understanding.Node, modelRef string) *world {
	t.Helper()
	out := proposal(func(m map[string]any) {
		m["slots"].(map[string]any)["subject_resource"] = map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": modelRef}
	})
	return newWorldWith(t, out, func(c *interpreter.Config) { c.Pack, c.Held = heldView{node: node}, held })
}

var heldNode = understanding.Node{Held: map[string]string{"subject_resource": "vert.thing"}}

func savedSlot(t *testing.T, w *world) map[string]any {
	t.Helper()
	if len(w.save.saved) != 1 {
		t.Fatalf("saved %d intents, want 1", len(w.save.saved))
	}
	var doc struct {
		Slots map[string]map[string]any `json:"slots"`
	}
	if err := json.Unmarshal(w.save.saved[0].JSON, &doc); err != nil {
		t.Fatal(err)
	}
	return doc.Slots["subject_resource"]
}

func TestExactlyOneHeldSubjectResolvesTheSlotWhateverTheModelSaid(t *testing.T) {
	held := &spyHeld{refs: []string{"vert.thing:T1"}}
	w := heldWorld(t, held, heldNode, "vert.thing:FORGED")
	if _, err := w.in.Interpret(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	slot := savedSlot(t, w)
	if slot["status"] != "RESOLVED" || slot["resolved_ref"] != "vert.thing:T1" {
		t.Errorf("slot = %v, want RESOLVED to the held subject, not the model's", slot)
	}
	if held.tenant != session.TenantID || held.who != session.PrincipalID || strings.Join(held.kinds, ",") != "vert.thing" {
		t.Errorf("asked for tenant %q principal %q kinds %v, want the session's and the pack's kind", held.tenant, held.who, held.kinds)
	}
}

func TestNoneOrSeveralHeldLeaveTheSlotUnresolvedAndTheModelsValueIsDropped(t *testing.T) {
	for name, refs := range map[string][]string{"none": nil, "several": {"vert.thing:T1", "vert.thing:T2"}} {
		w := heldWorld(t, &spyHeld{refs: refs}, heldNode, "vert.thing:FORGED")
		if _, err := w.in.Interpret(context.Background(), input()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		slot := savedSlot(t, w)
		if slot["status"] == "RESOLVED" || slot["resolved_ref"] != nil {
			t.Errorf("%s: slot = %v, want it unresolved with no reference", name, slot)
		}
	}
}

func TestAListThatCannotBeReadStopsTheTurnAndSavesNothing(t *testing.T) {
	w := heldWorld(t, &spyHeld{err: errors.New("boom")}, heldNode, "vert.thing:FORGED")
	_, err := w.in.Interpret(context.Background(), input())
	if !errors.Is(err, interpreter.ErrHeld) || strings.Contains(err.Error(), "boom") {
		t.Fatalf("err = %v, want ErrHeld with the cause out of the text", err)
	}
	if len(w.save.saved) != 0 {
		t.Errorf("saved %d intents after a failed read, want none", len(w.save.saved))
	}
}

func TestAReferenceOfAnotherKindIsRefused(t *testing.T) {
	for _, ref := range []string{"vert.other:T1", "T1", "vert.thing:", "vert.thing:a/b"} {
		w := heldWorld(t, &spyHeld{refs: []string{ref}}, heldNode, "vert.thing:FORGED")
		if _, err := w.in.Interpret(context.Background(), input()); !errors.Is(err, interpreter.ErrHeld) {
			t.Errorf("ref %q: err = %v, want ErrHeld", ref, err)
		}
	}
}

func TestANodeWithNoHeldSlotIsLeftAsTheModelProposedIt(t *testing.T) {
	held := &spyHeld{refs: []string{"vert.thing:T1"}}
	w := heldWorld(t, held, understanding.Node{}, "vert.thing:T9")
	if _, err := w.in.Interpret(context.Background(), input()); err != nil {
		t.Fatal(err)
	}
	if slot := savedSlot(t, w); slot["resolved_ref"] != "vert.thing:T9" || len(held.kinds) != 0 {
		t.Errorf("slot = %v, asked %v: want the model's value and no read", slot, held.kinds)
	}
}

func TestThePackViewAndTheListComeTogether(t *testing.T) {
	w := newWorld(t, proposal(nil))
	for name, mut := range map[string]func(*interpreter.Config){
		"held without pack": func(c *interpreter.Config) { c.Held = &spyHeld{} },
		"pack without held": func(c *interpreter.Config) { c.Pack = heldView{} },
	} {
		cfg := interpreter.Config{Compiler: w.comp, Gate: noGate{}, Recorder: w.rec, Saver: w.save}
		mut(&cfg)
		if _, err := interpreter.New(cfg); err == nil {
			t.Errorf("%s: New accepted it", name)
		}
	}
}

type noGate struct{}

func (noGate) Admit([]byte, understanding.Session, string) (understanding.Admission, error) {
	return understanding.Admission{}, errors.New("not used")
}
