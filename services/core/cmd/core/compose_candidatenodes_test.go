package main

import (
	"strings"
	"testing"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
)

// nodePack is a SYNTHETIC pack with one node that resolves a resource by candidate search, and one that does not.
const nodePack = `{
 "units":[{"code":"XTA","minor_exponent":2,"display_patterns":["{major}.{minor} XTA"]}],
 "intent_nodes":[
  {"node_id":"zed.item.investigate","slots":[
    {"name":"subject_resource","type":"Resource","resource_kind":"zed.item","resolution":"candidate_search"},
    {"name":"size","type":"Quantity"},{"name":"other","type":"Party"},{"name":"when","type":"TimeRef"},{"name":"why","type":"Reference"}],
   "disambiguation":{"strategy":"ranked_candidates","max_candidates_before_escalate":4,"options_key":"zed.options",
    "attribute_order":[{"name":"occurred_at","question_key":"zed.by_time","label_template":"{attr:occurred_at}"}]}},
  {"node_id":"zed.item.other","slots":[]}],
 "candidate_features":[
  {"key":"size_minor","value_type":"INTEGER","filter":"RANGE","source_role":"QUANTITY_MINOR"},
  {"key":"measure","value_type":"STRING","filter":"EQUALS","values":["XTA"],"source_role":"UNIT"},
  {"key":"occurred_at","value_type":"STRING","filter":"WINDOW","source_role":"OCCURRED_AT"},
  {"key":"other_name","value_type":"STRING","filter":"TEXT","source_role":"PARTY_NAME"}],
 "understanding":{"ranking":{"absolute_floor":"0.70","max_raw_candidates":20,"features":[
  {"id":"size","kind":"tolerance","field":"size_minor","weight":"0.5","tolerance_ratio":"0.01","unit_field":"measure"},
  {"id":"when","kind":"temporal","field":"occurred_at","weight":"0.25","tolerance_seconds":7200},
  {"id":"name","kind":"alias","field":"other_name","weight":"0.25"}]}}}`

type (
	stubIntents  struct{ trustport.CandidateIntents }
	stubReader   struct{ trustport.CandidateReader }
	stubRanker   struct{ trustport.CandidateRanker }
	stubLabeller struct{ trustport.CandidateLabeller }
)

// A1108, REQ-AMB-001: the candidate node is built from the pack's own data, and the adapter accepts what is built.
func TestTheCandidateNodesComeFromThePack(t *testing.T) {
	nodes, err := candidateNodes([]byte(nodePack), ceilings.MaxLabelDigitRun)
	if err != nil {
		t.Fatal(err)
	}
	if len(nodes) != 1 {
		t.Fatalf("%d nodes, want the one that ranks candidates", len(nodes))
	}
	n := nodes["zed.item.investigate"]
	got := []any{n.ReferenceSlot, n.ResourceKind, n.TimeSlot, n.AmountSlot, n.PartySlot, n.MaxRaw, n.TimeToleranceSeconds, n.AmountToleranceBP,
		n.Disambiguation.Floor, n.Disambiguation.MaxCandidates, n.Disambiguation.MaxDigitRun, n.Disambiguation.OptionsKey}
	want := []any{"subject_resource", "zed.item", "when", "size", "other", 20, 7200, 100, int64(7000), 4, ceilings.MaxLabelDigitRun, "zed.options"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d: %v, want %v", i, got[i], want[i])
		}
	}
	if p := n.Permitted["measure"]; len(p) != 1 || p[0] != "XTA" || len(n.Permitted) != 1 {
		t.Errorf("permitted %v", n.Permitted)
	}
	if a := n.Disambiguation.AttributeOrder; len(a) != 1 || a[0].Name != "occurred_at" || a[0].QuestionKey != "zed.by_time" || a[0].LabelTemplate != "{value}" {
		t.Errorf("attribute order %v", a)
	}
	if _, err := trustport.NewCandidates(trustport.CandidatesConfig{TenantID: "ten_alpha", Intents: stubIntents{}, Reader: stubReader{}, Ranker: stubRanker{}, Labeller: stubLabeller{}, Nodes: nodes}); err != nil {
		t.Fatalf("the adapter refuses the nodes: %v", err)
	}
}

// AGENT-16: nothing is defaulted. A pack that leaves out or doubles what a node needs gives no nodes.
//
// Codex P2 on noema#1467 (compose_candidatenodes.go:110) moved two cases out of this table: a ranking with no tolerance feature, or no temporal feature, is valid and builds (the cases are in
// TestARankingWithoutATemporalOrToleranceFeatureStillBuildsANode, which also pins that a declared feature that is not usable is still refused).
func TestAPackThatCannotFillACandidateNodeGivesNone(t *testing.T) {
	for name, edit := range map[string][2]string{
		"no time slot":               {`{"name":"when","type":"TimeRef"},`, ``},
		"two quantity slots":         {`{"name":"size","type":"Quantity"},`, `{"name":"size","type":"Quantity"},{"name":"size_b","type":"Quantity"},`},
		"no resource searched":       {`"resolution":"candidate_search"`, `"resolution":"none"`},
		"no raw bound":               {`"max_raw_candidates":20,`, ``},
		"no floor":                   {`"absolute_floor":"0.70",`, ``},
		"a floor finer than a basis": {`"absolute_floor":"0.70"`, `"absolute_floor":"0.700001"`},
		"no field table":             {`"source_role":"OCCURRED_AT"`, `"source_role":"NOT_A_ROLE"`},
		"no options key":             {`"options_key":"zed.options",`, ``},
		"nothing ranks":              {`"strategy":"ranked_candidates"`, `"strategy":"ask"`},
	} {
		if !strings.Contains(nodePack, edit[0]) {
			t.Fatalf("%s: the edit does not apply", name)
		}
		if nodes, err := candidateNodes([]byte(strings.Replace(nodePack, edit[0], edit[1], 1)), ceilings.MaxLabelDigitRun); err == nil {
			t.Errorf("%s: got %d nodes, want an error", name, len(nodes))
		}
	}
}

// Codex P2 on noema#1467 (ranker.go:126): the node's `expected_values` from the pack are carried into the candidate node.
func TestTheNodesExpectedValuesComeFromThePack(t *testing.T) {
	pack := strings.Replace(nodePack, `"options_key":"zed.options",`, `"options_key":"zed.options","party_matcher":{"matcher_ref":"zed/m.json","expected_values":{"measure":"XTA"}},`, 1)
	if pack == nodePack {
		t.Fatal("the edit did not apply")
	}
	nodes, err := candidateNodes([]byte(pack), ceilings.MaxLabelDigitRun)
	if err != nil {
		t.Fatal(err)
	}
	if got := nodes["zed.item.investigate"].Expected; len(got) != 1 || got["measure"] != "XTA" {
		t.Errorf("expected values %v, want measure=XTA", got)
	}
	plain, err := candidateNodes([]byte(nodePack), ceilings.MaxLabelDigitRun)
	if err != nil || len(plain["zed.item.investigate"].Expected) != 0 {
		t.Errorf("a node with none declared: %v, %v", plain["zed.item.investigate"].Expected, err)
	}
}
