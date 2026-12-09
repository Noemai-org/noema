package main

// compose_candidatedata.go reads what the pack says about candidate search (REQ-AMB-003, REQ-AMB-004; INV-14, AGENT-16): every slot name, number, key and template is the pack's. The one
// value the pack does not carry is the longest run of digits a label may show, which is the platform's ceiling (the last four, ceilings.MaxLabelDigitRun).

import (
	"encoding/json"
	"errors"
	"maps"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

var errCandidateData = errors.New("cmd/core: the pack's candidate data is missing, ambiguous or out of bounds")

// candidateData is the pack's data for the intent nodes that resolve a slot by candidate search. One read and one labeller serve them, so they agree on the kind and the templates.
type candidateData struct {
	nodes           map[string]trustport.CandidateNode
	resourceKind    string
	displayTemplate string
	attributeLabels map[string]string
}

type packCandidateDoc struct {
	Understanding struct {
		Ranking struct {
			AbsoluteFloor        string `json:"absolute_floor"`
			MaxRawCandidates     int    `json:"max_raw_candidates"`
			AmountToleranceRatio string `json:"amount_tolerance_ratio"`
			TimeToleranceSeconds int    `json:"time_tolerance_seconds"`
		} `json:"ranking"`
	} `json:"understanding"`
	IntentNodes []packCandidateNode `json:"intent_nodes"`
}

type packCandidateNode struct {
	NodeID string `json:"node_id"`
	Slots  []struct {
		Name         string `json:"name"`
		Type         string `json:"type"`
		ResourceKind string `json:"resource_kind"`
		Resolution   string `json:"resolution"`
	} `json:"slots"`
	Disambiguation *struct {
		MaxCandidatesBeforeEscalate int    `json:"max_candidates_before_escalate"`
		OptionsKey                  string `json:"options_key"`
		DisplayTemplate             string `json:"display_template"`
		AttributeOrder              []struct {
			Name          string `json:"name"`
			QuestionKey   string `json:"question_key"`
			LabelTemplate string `json:"label_template"`
		} `json:"attribute_order"`
	} `json:"disambiguation"`
}

// slots names the node's reference slot (the one resolved by candidate search) and the time, amount and party slots the search reads. Two of one role is ambiguous.
func (n packCandidateNode) slots() (out trustport.CandidateNode, searches bool, err error) {
	set := func(dst *string, name string) {
		if *dst != "" {
			err = errCandidateData
		}
		*dst = name
	}
	for _, s := range n.Slots {
		switch {
		case s.Resolution == "candidate_search":
			set(&out.ReferenceSlot, s.Name)
			out.ResourceKind = s.ResourceKind
		case s.Type == "TimeRef":
			set(&out.TimeSlot, s.Name)
		case s.Type == "Quantity":
			set(&out.AmountSlot, s.Name)
		case s.Type == "Party":
			set(&out.PartySlot, s.Name)
		}
	}
	return out, out.ReferenceSlot != "", err
}

func candidateDataFrom(pack []byte) (candidateData, error) {
	var doc packCandidateDoc
	if json.Unmarshal(pack, &doc) != nil {
		return candidateData{}, errCandidateData
	}
	r := doc.Understanding.Ranking
	floor, err1 := candidaterank.ParseBP(r.AbsoluteFloor)
	tolerance, err2 := candidaterank.ParseBP(r.AmountToleranceRatio)
	if err1 != nil || err2 != nil {
		return candidateData{}, errCandidateData
	}
	out := candidateData{nodes: map[string]trustport.CandidateNode{}}
	for _, n := range doc.IntentNodes {
		node, searches, err := n.slots()
		if !searches {
			continue
		}
		d := n.Disambiguation
		if err != nil || d == nil {
			return candidateData{}, errCandidateData
		}
		node.MaxRaw, node.TimeToleranceSeconds, node.AmountToleranceBP = r.MaxRawCandidates, r.TimeToleranceSeconds, int(tolerance)
		node.Disambiguation = intake.Disambiguation{Floor: floor, MaxCandidates: d.MaxCandidatesBeforeEscalate, MaxDigitRun: ceilings.MaxLabelDigitRun, OptionsKey: d.OptionsKey}
		labels := map[string]string{}
		for _, a := range d.AttributeOrder {
			labels[a.Name] = a.LabelTemplate // the labeller renders the pack's wording; Trust's template then shows that value as it is
			node.Disambiguation.AttributeOrder = append(node.Disambiguation.AttributeOrder, decide.AttributeSpec{Name: a.Name, QuestionKey: a.QuestionKey, LabelTemplate: "{value}"})
		}
		if len(out.nodes) > 0 && (node.ResourceKind != out.resourceKind || d.DisplayTemplate != out.displayTemplate || !maps.Equal(labels, out.attributeLabels)) {
			return candidateData{}, errCandidateData
		}
		out.nodes[n.NodeID], out.resourceKind, out.displayTemplate, out.attributeLabels = node, node.ResourceKind, d.DisplayTemplate, labels
	}
	if len(out.nodes) == 0 {
		return candidateData{}, errCandidateData
	}
	return out, nil
}
