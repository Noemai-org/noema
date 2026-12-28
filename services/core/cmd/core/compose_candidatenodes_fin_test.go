package main

import (
	"os"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
)

// A1108: the committed pack fills its candidate nodes.
func TestTheCommittedPackFillsItsCandidateNodes(t *testing.T) {
	pack, err := os.ReadFile("../../../../packs/fintech_v1.json")
	if err != nil {
		t.Fatal(err)
	}
	nodes, err := candidateNodes(pack, ceilings.MaxLabelDigitRun)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: "ten_alpha", Intents: stubIntents{}, Reader: stubReader{}, Ranker: stubRanker{}, Labeller: stubLabeller{}, Nodes: nodes}); err != nil {
		t.Fatalf("the adapter refuses the committed pack's nodes: %v", err)
	}
}
