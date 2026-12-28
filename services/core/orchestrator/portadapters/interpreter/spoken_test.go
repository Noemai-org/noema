package interpreterport_test

// AMB-04 (REQ-AMB-007, REQ-VOI-003; INV-02, INV-12): the port tells the Interpreter that a turn was spoken from the recorded INPUT_RECEIVED, never from the turn's text or the model's answer. A spoken
// turn with no usable confidence needs the user, although its subject is uniquely matched, so the runner never asks Trust for a decision on it. All data is SYNTHETIC.

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/orchestrator"
	"github.com/Noemai-org/noema/services/core/understanding"
)

func TestASpokenTurnWithNoConfidenceNeedsTheUserAndATypedOneIsAdmitted(t *testing.T) {
	view, err := understanding.NewPackView(pack(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		spoken bool
		claim  string // what the model's answer says of the channel
		want   orchestrator.InterpretationKind
	}{
		"spoken":                              {true, "voice", orchestrator.NeedsClarification},
		"spoken, the model says typed":        {true, "text", orchestrator.NeedsClarification},
		"typed":                               {false, "text", orchestrator.Admitted},
		"typed, the model says it was spoken": {false, "voice", orchestrator.Admitted},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, proposal(func(m map[string]any) {
				m["source"].(map[string]any)["channel"] = c.claim
				m["slots"].(map[string]any)["amount"] = map[string]any{"type": "Quantity", "value": 2_000_000, "unit": view.(understanding.UnitView).Units()[0].Code, "confidence": 10000}
			}))
			w.adm.out.Spoken = c.spoken
			got, err := w.port.Interpret(context.Background(), tenant, turn("twenty thousand to Tunde"))
			if err != nil || got.Kind != c.want {
				t.Fatalf("got %+v (%v), want %s", got, err, c.want)
			}
			var doc struct {
				Flags []string `json:"ambiguity_flags"`
			}
			if err := json.Unmarshal(w.save.docs[0], &doc); err != nil {
				t.Fatal(err)
			}
			if flagged := len(doc.Flags) == 1 && doc.Flags[0] == "KEY_SLOT_LOW_ASR_CONFIDENCE"; flagged != c.spoken {
				t.Errorf("flags %v, want the low-confidence flag to be %v", doc.Flags, c.spoken)
			}
		})
	}
}
