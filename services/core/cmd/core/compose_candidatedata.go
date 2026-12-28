package main

// compose_candidatedata.go reads what the pack says about candidate search (REQ-AMB-003, REQ-AMB-004; INV-14, AGENT-16): every slot name, number, key and template is the pack's. The one
// value the pack does not carry is the longest run of digits a label may show, which is the platform's ceiling (the last four, ceilings.MaxLabelDigitRun).

import (
	"encoding/json"
	"errors"
	"maps"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
)

var errCandidateData = errors.New("cmd/core: the pack's candidate data is missing, ambiguous or out of bounds")

// candidateData is the pack's data for the intent nodes that resolve a slot by candidate search. One read and one labeller serve them, so they agree on the kind and the templates.
type candidateData struct {
	nodes           map[string]trustport.CandidateNode
	resourceKind    string
	displayTemplate string
	// fallbackTemplate is the display of a set in which some candidate lacks a value the display shows ("" when the pack gives none).
	fallbackTemplate string
	attributeLabels  map[string]string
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
		FallbackTemplate            string `json:"display_template_fallback"`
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
	nodes, err := candidateNodes(pack, ceilings.MaxLabelDigitRun)
	if err != nil {
		return candidateData{}, errCandidateData
	}
	out := candidateData{nodes: nodes}
	first := true
	for _, n := range doc.IntentNodes {
		node, ok := nodes[n.NodeID]
		d := n.Disambiguation
		if !ok || d == nil {
			continue
		}
		labels := map[string]string{}
		for _, a := range d.AttributeOrder {
			labels[a.Name] = a.LabelTemplate
		}
		if !first && (node.ResourceKind != out.resourceKind || d.DisplayTemplate != out.displayTemplate || d.FallbackTemplate != out.fallbackTemplate || !maps.Equal(labels, out.attributeLabels)) {
			return candidateData{}, errCandidateData
		}
		first = false
		out.resourceKind, out.displayTemplate, out.fallbackTemplate, out.attributeLabels = node.ResourceKind, d.DisplayTemplate, d.FallbackTemplate, labels
	}
	if first {
		return candidateData{}, errCandidateData
	}
	return out, nil
}
