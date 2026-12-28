package interpreter_test

// AMB-04 (REQ-AMB-007, REQ-VOI-003; INV-02, INV-06; EC-A11): on a spoken turn the core, not the model service, decides whether a key slot (a quantity, a party or a time) was heard well enough.
// Below the configured threshold, or with a confidence that is missing, unusable or contradicted, the saved intent carries KEY_SLOT_LOW_ASR_CONFIDENCE and Trust reads it as unresolved. That a turn
// is spoken is the caller's fact, never the model's. The real gate over the real pack; the model service, the Record and the store are spies. All data is SYNTHETIC; the threshold is test data (the
// adopted value, DEC-2026-10-17), which the code under test does not hold.

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"pgregory.net/rapid"

	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/understanding/interpreter"
)

const (
	lowSpeech = "KEY_SLOT_LOW_ASR_CONFIDENCE"
	adopted   = 8500
)

// packUnit is a unit the pack declares, and keySlotNodes are its intent nodes that hold the three key slots: both are the pack's data, read here at run time (INV-14).
var packUnit, keySlotNodes = readPack()

func readPack() (unit string, nodes []string) {
	raw, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		panic(err)
	}
	var pack struct {
		Units []struct {
			Code string `json:"code"`
		} `json:"units"`
		IntentNodes []struct {
			NodeID string `json:"node_id"`
			Slots  []struct {
				Name string `json:"name"`
			} `json:"slots"`
		} `json:"intent_nodes"`
	}
	if err := json.Unmarshal(raw, &pack); err != nil {
		panic(err)
	}
	for _, n := range pack.IntentNodes {
		found := 0
		for _, s := range n.Slots {
			if s.Name == "amount" || s.Name == "counterparty" || s.Name == "when" {
				found++
			}
		}
		if found == 3 {
			nodes = append(nodes, n.NodeID)
		}
	}
	return pack.Units[0].Code, nodes
}

func withThreshold(bp int) func(*interpreter.Config) {
	return func(c *interpreter.Config) { c.KeySlotThresholdBP = bp }
}

func keySlot(kind string, confidence any) map[string]any {
	var s map[string]any
	switch kind {
	case "amount":
		s = map[string]any{"type": "Quantity", "value": 2_000_000, "unit": packUnit}
	case "counterparty":
		s = map[string]any{"type": "Party", "surface_form": "Tunde"}
	case "when":
		s = map[string]any{"type": "TimeRef", "surface_form": "yesterday"}
	}
	if confidence != nil {
		s["confidence"] = confidence
	}
	return s
}

// spokenProposal is a proposal of a spoken turn: every required slot resolved to one unique match, no flag of the model's, the utterance's confidence and the given key slots.
func spokenProposal(utterance any, slots map[string]any) []byte {
	return proposal(func(m map[string]any) {
		m["source"].(map[string]any)["channel"] = "voice"
		m["source"].(map[string]any)["asr_confidence"] = utterance
		for k, v := range slots {
			m["slots"].(map[string]any)[k] = v
		}
	})
}

// interpretTurn runs one turn and returns the flags of the saved intent; saved is false when the gate refused it.
func interpretTurn(t *testing.T, doc []byte, spoken bool, thresholdBP int) (flags []string, saved bool) {
	t.Helper()
	w := newWorldWith(t, doc, withThreshold(thresholdBP))
	in := input()
	in.Spoken = spoken
	if _, err := w.in.Interpret(context.Background(), in); err != nil {
		if len(w.save.saved) != 0 {
			t.Fatalf("an intent was saved with an error: %v", err)
		}
		return nil, false
	}
	var out struct {
		Flags []string `json:"ambiguity_flags"`
	}
	if err := json.Unmarshal(w.save.saved[0].JSON, &out); err != nil {
		t.Fatal(err)
	}
	return out.Flags, true
}

func TestTheKeySlotThresholdIsDecidedAt0849And085And0851(t *testing.T) {
	for _, slot := range []string{"amount", "counterparty", "when"} {
		for bp, low := range map[int]bool{8490: true, 8499: true, 8500: false, 8510: false} {
			t.Run(fmt.Sprintf("%s slot at %d", slot, bp), func(t *testing.T) {
				flags, saved := interpretTurn(t, spokenProposal(10000, map[string]any{slot: keySlot(slot, bp)}), true, adopted)
				if !saved || slices.Contains(flags, lowSpeech) != low {
					t.Errorf("saved %v, flags %v: want the low-confidence flag to be %v", saved, flags, low)
				}
			})
			t.Run(fmt.Sprintf("utterance with %s at %d", slot, bp), func(t *testing.T) {
				flags, saved := interpretTurn(t, spokenProposal(bp, map[string]any{slot: keySlot(slot, 10000)}), true, adopted)
				if !saved || slices.Contains(flags, lowSpeech) != low {
					t.Errorf("saved %v, flags %v: want the low-confidence flag to be %v", saved, flags, low)
				}
			})
		}
	}
}

func TestASpokenTurnWhoseConfidenceCannotBeReliedOnReadsAsLow(t *testing.T) {
	good := map[string]any{"amount": keySlot("amount", 9900)}
	cases := map[string]struct {
		doc       []byte
		threshold int
	}{
		"no threshold is configured":            {spokenProposal(9900, good), 0},
		"no threshold and no key slot":          {spokenProposal(9900, nil), 0},
		"the utterance has no confidence":       {spokenProposal(nil, good), adopted},
		"a key slot has no confidence":          {spokenProposal(9900, map[string]any{"amount": keySlot("amount", nil)}), adopted},
		"the second key slot is low":            {spokenProposal(9900, map[string]any{"amount": keySlot("amount", 9900), "when": keySlot("when", 100)}), adopted},
		"the model leaves the key slot out":     {spokenProposal(8499, nil), adopted},
		"the model says the turn was typed":     {proposal(func(m map[string]any) { m["slots"].(map[string]any)["amount"] = keySlot("amount", 9900) }), adopted},
		"typed, and yet a perfect confidence":   {proposal(func(m map[string]any) { m["source"].(map[string]any)["asr_confidence"] = 10000 }), adopted},
		"an unresolved key slot is still low":   {spokenProposal(9900, map[string]any{"amount": map[string]any{"type": "Quantity", "value": 1, "unit": packUnit, "status": "UNRESOLVED"}}), adopted},
		"the model already raised the flag":     {proposal(withSlots(good, lowSpeech)), adopted},
		"the model raised another flag as well": {proposal(withSlots(good, "Z_OTHER", "A_OTHER")), adopted},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			flags, saved := interpretTurn(t, c.doc, true, c.threshold)
			if !saved || !slices.Contains(flags, lowSpeech) {
				t.Fatalf("saved %v, flags %v: want %s", saved, flags, lowSpeech)
			}
			if !slices.IsSorted(flags) || len(slices.Compact(slices.Clone(flags))) != len(flags) {
				t.Errorf("flags %v: want them sorted and without a repeat", flags)
			}
		})
	}
}

// A confidence outside 0 to 10000 is refused by the gate; adding the flag must not repair such an object, nor one whose flags are missing (REQ-INT-002).
func TestTheRuleNeverRepairsAnObjectTheGateRefuses(t *testing.T) {
	cases := map[string][]byte{
		"utterance above the range": spokenProposal(10001, nil),
		"utterance below the range": spokenProposal(-1, nil),
		"slot above the range":      spokenProposal(9900, map[string]any{"amount": keySlot("amount", 10001)}),
		"slot with a fraction":      spokenProposal(9900, map[string]any{"amount": keySlot("amount", 0.99)}),
		"slot in words":             spokenProposal(9900, map[string]any{"amount": keySlot("amount", "10000")}),
		"no flags member":           proposal(func(m map[string]any) { delete(m, "ambiguity_flags") }),
		"null flags":                proposal(func(m map[string]any) { m["ambiguity_flags"] = nil }),
		"a repeated flag":           proposal(func(m map[string]any) { m["ambiguity_flags"] = []any{"A_OTHER", "A_OTHER"} }),
		"no slots member":           proposal(func(m map[string]any) { delete(m, "slots") }),
		"flags that are not text":   proposal(func(m map[string]any) { m["ambiguity_flags"] = []any{1} }),
	}
	for name, doc := range cases {
		if flags, saved := interpretTurn(t, doc, true, adopted); saved {
			t.Errorf("%s: saved with flags %v, want nothing saved", name, flags)
		}
	}
}

func TestATypedTurnIsUnaffected(t *testing.T) {
	for name, doc := range map[string][]byte{
		"a key slot below the threshold": proposal(withSlots(map[string]any{"amount": keySlot("amount", 100)})),
		"a key slot with no confidence":  proposal(withSlots(map[string]any{"when": keySlot("when", nil)})),
	} {
		for _, threshold := range []int{0, adopted} {
			if flags, saved := interpretTurn(t, doc, false, threshold); !saved || len(flags) != 0 {
				t.Errorf("%s, threshold %d: saved %v, flags %v; want none", name, threshold, saved, flags)
			}
		}
	}
}

func TestAThresholdThatIsNotAConfidenceIsRefused(t *testing.T) {
	w := newWorld(t, proposal(nil))
	for bp, ok := range map[int]bool{-1: false, 0: true, 1: true, 10000: true, 10001: false} {
		_, err := interpreter.New(interpreter.Config{Compiler: w.comp, Gate: mustGate(t), Recorder: w.rec, Saver: w.save, KeySlotThresholdBP: bp})
		if (err == nil) != ok {
			t.Errorf("threshold %d: err %v, want accepted %v", bp, err, ok)
		}
	}
}

// The card's property: for any key slots, any threshold and any words of the model about the turn, a spoken turn with a key slot below the threshold is never a resolved intent, although its one
// subject is uniquely matched. Only a ResolvedIntent can be allowed or confirmed (decide: an UnresolvedIntent has Clarify and Escalate and nothing else), so no write decision can follow.
func TestPropertyALowKeySlotOnASpokenTurnNeverYieldsAWriteDecision(t *testing.T) {
	if len(keySlotNodes) == 0 {
		t.Fatal("the pack has no intent node with the three key slots")
	}
	rapid.Check(t, func(rt *rapid.T) {
		threshold := rapid.IntRange(0, 10000).Draw(rt, "threshold")
		names := rapid.SliceOfNDistinct(rapid.SampledFrom([]string{"amount", "counterparty", "when"}), 0, 3, rapid.ID[string]).Draw(rt, "key slots")
		confidence := rapid.OneOf(rapid.IntRange(0, 10000), rapid.IntRange(max(0, threshold-2), min(10000, threshold+2)))
		claim := rapid.SampledFrom([]string{"voice", "voice", "voice", "text"}).Draw(rt, "the model's channel")
		utterance := confidence.Draw(rt, "utterance")
		missing := rapid.IntRange(0, 9).Draw(rt, "missing") == 0
		low := threshold == 0 || claim != "voice" || utterance < threshold || (missing && len(names) > 0)
		slots := map[string]any{}
		for i, n := range names {
			c := confidence.Draw(rt, n)
			low = low || c < threshold
			slots[n] = keySlot(n, c)
			if missing && i == 0 {
				slots[n] = keySlot(n, nil)
			}
		}
		node := rapid.SampledFrom(keySlotNodes).Draw(rt, "node")
		flags, saved := interpretTurn(t, spokenAt(node, claim, utterance, slots), true, threshold)
		if !saved {
			rt.Fatal("the gate refused a well-formed proposal")
		}
		view := decide.IntentView{Version: 1, MaterialFlags: flags, RequiredSlots: map[string]decide.SlotStatus{"subject_resource": decide.SlotResolved}}
		if _, resolved := decide.Admit(view).Resolved(); resolved == low {
			rt.Fatalf("threshold %d, flags %v: resolved %v with a low key slot %v", threshold, flags, resolved, low)
		}
	})
}

func spokenAt(node, claim string, utterance int, slots map[string]any) []byte {
	return proposal(func(m map[string]any) {
		source, have := m["source"].(map[string]any), m["slots"].(map[string]any)
		source["channel"], source["asr_confidence"] = claim, utterance
		if node != m["intent_node"] {
			m["intent_node"], m["desired_outcome_refs"] = node, []any{}
			delete(have, "question_type")
		}
		for k, v := range slots {
			have[k] = v
		}
	})
}
