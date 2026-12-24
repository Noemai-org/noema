package main

// TRU-06 (A1975; REQ-TRU-006; INV-14, INV-16): T12 needs the pack's clocks and limits, and no table of queues and priorities. Every value is SYNTHETIC.

import (
	"encoding/json"
	"testing"

	"github.com/Noemai-org/noema/services/core/trust/clocks"
	"github.com/Noemai-org/noema/services/core/trust/intake"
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

func TestTheBoundPacksClockCrossesItsBoundaryAtItsOwnDeadline(t *testing.T) { // EC-T05, REQ-TRU-006: the pack's clock, its limits and an anchor read from the sealed evidence; the phase changes at the deadline and a second before it has not
	c := ckAdapter(t, []any{map[string]any{"complaint_ref": "cmp_1", "clock_started_at": "2026-11-10T09:00:00Z"}}, nil)
	set, err := c.Applicable(tiDeadline(t), intake.ClockQuery{TenantID: "ten_aa", IntentNode: ckNodeWithClock, SnapshotID: "evs_s1"})
	if err != nil || len(set.Clocks) != 1 || set.Clocks[0].Anchor == nil {
		t.Fatalf("clocks %+v, %v", set, err)
	}
	one := set.Clocks[0]
	deadline := *one.Anchor + one.Clock.DurationSeconds
	for now, want := range map[int64]clocks.Phase{*one.Anchor: clocks.Running, deadline - 1: clocks.AtRisk, deadline: clocks.Breached, deadline + 86_400: clocks.Breached} {
		st, err := clocks.Evaluate(one.Clock, one.Anchor, now, set.AtRisk)
		if err != nil || st.Phase != want || st.Label != "SYNTHETIC" {
			t.Errorf("at %d: %s labelled %q, %v; want %s labelled SYNTHETIC", now, st.Phase, st.Label, err, want)
		}
	}
	if _, err := clocks.Evaluate(one.Clock, one.Anchor, *one.Anchor-1, set.AtRisk); err == nil { // the clock jumped back: no phase is guessed (INV-16)
		t.Error("a clock before its anchor was given a phase")
	}
}
