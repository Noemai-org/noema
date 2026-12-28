package reconstruct_test

// EXE-18, BEN-42 (REQ-AUD-003, REQ-TRU-010; INV-25; A1891, A2049): whether a matter was handed off is a question about the mode its decision was made in, so the served decision shows that mode, as the
// Record holds it. A decision that recorded none shows none: nothing is filled in. A word that is no mode is refused, never served. SYNTHETIC.

import "testing"

func TestTheDecisionFactsShowTheModeOfTheDecision(t *testing.T) {
	for i, mode := range []string{"OFF", "READ", "SHADOW", "ASSISTED", "GOVERNED", ""} {
		payload := map[string]any{"decision_outcome": "ESCALATE", "decision_id": "dec_synth0801", "reason_codes": []any{"synth_reason"}}
		if mode != "" {
			payload["mode"] = mode
		}
		w := newWorld(t)
		corr := "corr_mode" + string(rune('a'+i))
		w.append(t, tenant, corr, ev{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0801", payload: payload})
		raw, err := build(t, w, tenant, corr)
		if err != nil {
			t.Fatalf("%q: %v", mode, err)
		}
		items := parse(t, raw).section("DECISION")
		if len(items) != 1 {
			t.Fatalf("%q: %d decisions", mode, len(items))
		}
		got, shown := items[0].Facts["mode"]
		if mode == "" && shown || mode != "" && got != mode {
			t.Errorf("a decision made in %q shows %v (shown %v)", mode, got, shown)
		}
	}
}

func TestAWordThatIsNoModeIsRefusedAndNotServed(t *testing.T) {
	for i, mode := range []any{"governed", "AUTOPILOT", "", 3, nil} {
		w := newWorld(t)
		corr := "corr_nomode" + string(rune('a'+i))
		w.append(t, tenant, corr, ev{writtenBy: "core-trust", eventType: "DECISION_MADE", objectRef: "dec_synth0802", payload: map[string]any{"decision_outcome": "ESCALATE", "decision_id": "dec_synth0802", "mode": mode}})
		if _, err := build(t, w, tenant, corr); err == nil {
			t.Errorf("the mode %v was served", mode)
		}
	}
}
