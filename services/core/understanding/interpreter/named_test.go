package interpreter_test

// AMB-01 (US-07, EC-A13; REQ-INT-001, REQ-AMB-001, REQ-TRU-003; INV-02, INV-12, INV-16; AGENT-09): the resource a person named is read from their own words, never from the model's, and its owner from
// the session's principal. The slot and the form of a reference are given by the caller; this package names neither. SYNTHETIC data.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/platform/namedref"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

type spyOwner struct {
	owned, unknown bool
	err            error
	asked          []interpreter.OwnerQuery
}

func (s *spyOwner) Owns(_ context.Context, q interpreter.OwnerQuery) (bool, bool, error) {
	s.asked = append(s.asked, q)
	return s.owned, !s.unknown, s.err
}

// nameNode and nameKind are those of the proposal these tests compile.
var nameNode, nameKind = func() (node, kind string) {
	var doc struct {
		Node  string `json:"intent_node"`
		Slots map[string]struct {
			Ref string `json:"resolved_ref"`
		} `json:"slots"`
	}
	if err := json.Unmarshal(proposal(nil), &doc); err != nil {
		panic(err)
	}
	kind, _, _ = strings.Cut(doc.Slots["subject_resource"].Ref, ":")
	return doc.Node, kind
}()

func nameWorld(t *testing.T, o *spyOwner, change func(m map[string]any)) *world {
	t.Helper()
	return newWorldWith(t, proposal(change), func(c *interpreter.Config) {
		c.Named = map[string]namedref.Slot{nameNode: {Name: "subject_resource", Kind: nameKind, Format: namedref.Format{Prefix: "TX", MinDigits: 4, MaxDigits: 12}}}
		c.Owner, c.SettledFlags = o, []string{"NO_TRANSACTION_MATCH"}
	})
}

func nameInput(text string) interpreter.Input {
	in := input()
	in.Request.CanonicalInput, _ = json.Marshal(map[string]string{"text": text})
	return in
}

func nameSlot(slot map[string]any, flags ...any) func(m map[string]any) {
	return func(m map[string]any) {
		m["slots"].(map[string]any)["subject_resource"] = slot
		m["ambiguity_flags"] = append([]any{}, flags...)
	}
}

func savedFlags(t *testing.T, w *world) string {
	t.Helper()
	var doc struct {
		Flags []string `json:"ambiguity_flags"`
	}
	if err := json.Unmarshal(w.save.saved[0].JSON, &doc); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprint(doc.Flags)
}

func TestAMB01WhatThePersonNamedReplacesWhatTheModelFound(t *testing.T) {
	model := map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": nameKind + ":TX9999", "surface_form": "that one", "confidence": 9900}
	for owned, want := range map[bool]struct{ slot, flags string }{
		true:  {"map[resolved_ref:" + nameKind + ":TX2077 status:RESOLVED surface_form:TX2077 type:Resource]", "[MULTIPLE_TRANSACTIONS_MATCH]"},
		false: {"map[status:UNRESOLVED surface_form:TX2077 type:Resource]", "[NO_TRANSACTION_MATCH MULTIPLE_TRANSACTIONS_MATCH]"},
	} {
		o := &spyOwner{owned: owned}
		w := nameWorld(t, o, nameSlot(model, "NO_TRANSACTION_MATCH", "MULTIPLE_TRANSACTIONS_MATCH"))
		if _, err := w.in.Interpret(context.Background(), nameInput("where is tx2077?")); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(savedSlot(t, w)); got != want.slot || savedFlags(t, w) != want.flags {
			t.Errorf("owned %v: slot %s, flags %s; want %+v", owned, got, savedFlags(t, w), want)
		}
		if q := (interpreter.OwnerQuery{TenantID: session.TenantID, PrincipalID: session.PrincipalID, CorrelationID: corr, IntentNode: nameNode, Ref: nameKind + ":TX2077"}); len(o.asked) != 1 || o.asked[0] != q {
			t.Errorf("asked %+v; want the session's own, %+v", o.asked, q)
		}
	}
}

// A turn that names no single resource, a spoken one and one whose owner cannot be told are left as they were compiled, but the model's words never stand for the person's.
func TestAMB01TheModelCannotSayThePersonNamedAResource(t *testing.T) {
	for name, c := range map[string]struct {
		text    string
		spoken  bool
		unknown bool
		asked   int
	}{"none": {text: "where is it"}, "two": {text: "TX2077 or TX2078"}, "spoken": {text: "where is TX2077", spoken: true}, "the owner cannot be told": {text: "where is TX2077", unknown: true, asked: 1}} {
		o := &spyOwner{unknown: c.unknown, owned: c.unknown}
		w := nameWorld(t, o, nameSlot(map[string]any{"type": "Resource", "status": "RESOLVED", "resolved_ref": nameKind + ":TX2077", "surface_form": "TX2077"}, "NO_TRANSACTION_MATCH"))
		in := nameInput(c.text)
		in.Spoken = c.spoken
		if _, err := w.in.Interpret(context.Background(), in); err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprint(savedSlot(t, w)); got != "map[resolved_ref:"+nameKind+":TX2077 status:RESOLVED type:Resource]" || len(o.asked) != c.asked {
			t.Errorf("%s: slot %s, asked %v", name, got, o.asked)
		}
	}
	w := nameWorld(t, &spyOwner{}, nameSlot(map[string]any{"type": "Resource", "status": "UNRESOLVED", "surface_form": "the TX2077 one"}))
	if _, err := w.in.Interpret(context.Background(), nameInput("where is it")); err != nil || savedSlot(t, w)["surface_form"] != "the TX2077 one" {
		t.Errorf("words that are no bare reference were changed: %v, %v", savedSlot(t, w), err)
	}
}

func TestAMB01AnOwnerThatCannotBeReadStopsTheTurn(t *testing.T) { // INV-16
	w := nameWorld(t, &spyOwner{owned: true, err: errors.New("synthetic")}, nil)
	if _, err := w.in.Interpret(context.Background(), nameInput("where is TX2077")); !errors.Is(err, interpreter.ErrNamed) || len(w.save.saved) != 0 {
		t.Errorf("%v, %d saved; want nothing guessed and nothing saved", err, len(w.save.saved))
	}
}

func TestAMB01TheSlotsAndTheOwnerComeTogether(t *testing.T) {
	var whole interpreter.Config
	newWorldWith(t, proposal(nil), func(c *interpreter.Config) { whole = *c })
	for name, cfg := range map[string]interpreter.Config{
		"no owner": {Named: map[string]namedref.Slot{nameNode: {}}}, "no slots": {Owner: &spyOwner{}},
	} {
		cfg.Compiler, cfg.Recorder, cfg.Saver, cfg.Gate = whole.Compiler, whole.Recorder, whole.Saver, whole.Gate
		if _, err := interpreter.New(cfg); err == nil {
			t.Errorf("%s: built", name)
		}
	}
}
