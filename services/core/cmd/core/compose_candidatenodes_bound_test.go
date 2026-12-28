package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
)

type stubUnboundedReader struct{ stubReader }

func (stubUnboundedReader) ReadUnbounded(context.Context, contracts.CandidatesRequestV3) (contracts.CandidatesResponseV3, error) {
	return contracts.CandidatesResponseV3{}, nil
}

const timeSlot = `,{"name":"when","type":"TimeRef"}`

func withKinds(pack, kinds string) []byte {
	return []byte(strings.Replace(pack, `"intent_nodes":[`, `"resource_kinds":`+kinds+`,"intent_nodes":[`, 1))
}

// A1184, A1187(3): a resource kind that does not say `time_bounded: false` is time-bounded, so its node needs a time slot.
func TestAResourceKindThatDoesNotSayOtherwiseIsTimeBounded(t *testing.T) {
	noTime := strings.Replace(nodePack, timeSlot, "", 1)
	for name, kinds := range map[string]string{"no table": `{}`, "no entry": `{"zed.other":{"time_bounded":false}}`, "no flag": `{"zed.item":{}}`, "true": `{"zed.item":{"time_bounded":true}}`} {
		if _, err := candidateNodes(withKinds(noTime, kinds), ceilings.MaxLabelDigitRun); err == nil {
			t.Errorf("%s: a node with no time slot was built", name)
		}
		nodes, err := candidateNodes(withKinds(nodePack, kinds), ceilings.MaxLabelDigitRun)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n := nodes["zed.item.investigate"]; n.Unbounded || n.TimeSlot != "when" {
			t.Errorf("%s: unbounded %v, time slot %q", name, n.Unbounded, n.TimeSlot)
		}
	}
}

// A1184: a kind marked not time-bounded gives a node with no window, which the adapter accepts. One that also has a time slot says two things and is refused.
func TestAResourceKindMarkedNotTimeBoundedGivesANodeWithNoWindow(t *testing.T) {
	kinds := `{"zed.item":{"time_bounded":false}}`
	nodes, err := candidateNodes(withKinds(strings.Replace(nodePack, timeSlot, "", 1), kinds), ceilings.MaxLabelDigitRun)
	if err != nil {
		t.Fatal(err)
	}
	if n := nodes["zed.item.investigate"]; !n.Unbounded || n.TimeSlot != "" || n.TimeToleranceSeconds != 0 {
		t.Errorf("node %+v", n)
	}
	cfg := trustport.CandidatesConfig{TenantID: "ten_synth01", Intents: stubIntents{}, Reader: stubUnboundedReader{}, Ranker: stubRanker{}, Labeller: stubLabeller{}, Nodes: nodes}
	if _, err := trustport.NewCandidates(cfg); err != nil {
		t.Errorf("the adapter refuses the node: %v", err)
	}
	if _, err := candidateNodes(withKinds(nodePack, kinds), ceilings.MaxLabelDigitRun); err == nil {
		t.Error("a kind that is not time-bounded, on a node with a time slot, was accepted")
	}
}

// AMB-03 (REQ-AMB-005, AGENT-16): the filler words of an answer are the pack's, as they stand; a word that could never be one word of an answer stops the start.
func TestAMB03ANodesFillerWordsAreThePacksOwnAndABadOneRefusesThePack(t *testing.T) {
	const at = `"max_candidates_before_escalate"`
	if !strings.Contains(nodePack, at) {
		t.Fatal("the test pack has another shape")
	}
	usable := func(words string) ([]string, error) {
		nodes, err := candidateNodes([]byte(strings.Replace(nodePack, at, words+at, 1)), ceilings.MaxLabelDigitRun)
		if err != nil {
			t.Fatal(err)
		}
		_, err = trustport.NewCandidates(trustport.CandidatesConfig{TenantID: "ten_synth01", Intents: stubIntents{}, Reader: stubReader{}, Ranker: stubRanker{}, Labeller: stubLabeller{}, Nodes: nodes})
		return nodes["zed.item.investigate"].Disambiguation.AnswerWords, err
	}
	for words, want := range map[string]int{``: 0, `"answer_words":["the","wey"],`: 2} {
		if got, err := usable(words); len(got) != want || err != nil {
			t.Errorf("%s: %v, %v; want %d words", words, got, err, want)
		}
	}
	for _, bad := range []string{"", "The", "the one", "o'clock", "1st"} {
		if _, err := usable(`"answer_words":["the","` + bad + `"],`); err == nil {
			t.Errorf("%q: the pack was accepted", bad)
		}
	}
}
