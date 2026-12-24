package main

// TRU-06 (A1975; REQ-TRU-006; INV-14, INV-16): T12 needs the pack's clocks and limits, and no table of queues and priorities. Every value is SYNTHETIC.

import (
	"encoding/json"
	"testing"
)

func TestTheClocksInputIsBuiltWithoutARoutingOfQueues(t *testing.T) {
	in := tiInWithLists(t)
	in.Verified.PriorityRouting = nil
	got, err := buildTrustInputs(in)
	if err != nil || got.Clocks == nil {
		t.Fatalf("Clocks %v, gaps %v, %v; want the input: a clock's phase needs no queue", got.Clocks, got.Gaps, err)
	}
}

func TestEveryClockOfTheBoundPackIsLabelledSynthetic(t *testing.T) { // AGENT-25, TRU-06 done_when
	var pack struct {
		Clocks []struct {
			ID    string `json:"clock_id"`
			Label string `json:"label"`
		} `json:"clocks"`
	}
	if err := json.Unmarshal(tiInWithLists(t).Verified.Pack, &pack); err != nil || len(pack.Clocks) == 0 {
		t.Fatalf("%d clocks, %v: the test proves nothing", len(pack.Clocks), err)
	}
	for _, c := range pack.Clocks {
		if c.Label != "SYNTHETIC" {
			t.Errorf("clock %s is labelled %q", c.ID, c.Label)
		}
	}
}
