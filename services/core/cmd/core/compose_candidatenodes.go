package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math/big"
	"regexp"

	trustport "github.com/Noemai-org/noema/services/core/orchestrator/portadapters/trust"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// The pack's own words for how a node resolves its resource and which ranking features give a tolerance.
const (
	rankedStrategy   = "ranked_candidates"
	searchResolution = "candidate_search"
	featureTolerance = "tolerance"
	featureTemporal  = "temporal"
	basisPoints      = 10_000
	// renderedLabel is the intake's label template when the labeller has already rendered the pack's own template for the attribute.
	renderedLabel = "{value}"
)

var errCandidateNodes = errors.New("the pack's candidate node data is not usable")

var packDecimal = regexp.MustCompile(`\A[0-9]{1,9}(\.[0-9]{1,18})?\z`)

type nodeSlot struct {
	Name         string `json:"name"`
	Type         string `json:"type"`
	ResourceKind string `json:"resource_kind"`
	Resolution   string `json:"resolution"`
}

type nodeRanking struct {
	Floor    string `json:"absolute_floor"`
	MaxRaw   int    `json:"max_raw_candidates"`
	Features []struct {
		Kind             string `json:"kind"`
		Field            string `json:"field"`
		ToleranceRatio   string `json:"tolerance_ratio"`
		ToleranceSeconds *int   `json:"tolerance_seconds"`
	} `json:"features"`
}

// candidateNodes builds, from the pack's bytes, the candidate data of every intent node that ranks candidates (A1108). maxDigitRun is the deployment's bound on a label's digits; the
// pack does not hold it. Nothing has a default: a node the pack cannot fill is an error, never a node with a guessed value (AGENT-16).
func candidateNodes(pack []byte, maxDigitRun int) (map[string]trustport.CandidateNode, error) {
	var doc struct {
		Nodes []struct {
			ID             string     `json:"node_id"`
			Slots          []nodeSlot `json:"slots"`
			Disambiguation struct {
				Strategy      string       `json:"strategy"`
				MaxCandidates int          `json:"max_candidates_before_escalate"`
				AutoMargin    *json.Number `json:"auto_resolve_margin"`
				OptionsKey    string       `json:"options_key"`
				AnswerWords   []string     `json:"answer_words"`
				PartyMatcher  struct {
					Expected map[string]string `json:"expected_values"`
				} `json:"party_matcher"`
				Order []struct {
					Name        string `json:"name"`
					QuestionKey string `json:"question_key"`
				} `json:"attribute_order"`
			} `json:"disambiguation"`
		} `json:"intent_nodes"`
		Understanding struct {
			Ranking nodeRanking `json:"ranking"`
		} `json:"understanding"`
		Kinds map[string]struct {
			TimeBounded *bool `json:"time_bounded"`
		} `json:"resource_kinds"`
	}
	if err := json.Unmarshal(pack, &doc); err != nil {
		return nil, fmt.Errorf("%w: not a pack document", errCandidateNodes)
	}
	fields, err := candidatefields.Parse(pack)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errCandidateNodes, err)
	}
	ranking := doc.Understanding.Ranking
	floor, ok := toBasisPoints(ranking.Floor)
	if !ok || ranking.MaxRaw < 1 {
		return nil, fmt.Errorf("%w: the ranking needs a floor and a bound on raw candidates", errCandidateNodes)
	}
	permitted := map[string][]string{}
	for _, f := range fields.Fields() {
		if len(f.Values) > 0 {
			permitted[f.Key] = f.Values
		}
	}
	nodes := map[string]trustport.CandidateNode{}
	for _, n := range doc.Nodes {
		if n.Disambiguation.Strategy != rankedStrategy {
			continue
		}
		node, times, ok := slotsOf(n.Slots)
		// A1187(3): only a kind that says `time_bounded: false` is searched without a window.
		kind := doc.Kinds[node.ResourceKind].TimeBounded
		node.Unbounded = kind != nil && !*kind
		wantTimes := 1
		if node.Unbounded {
			wantTimes = 0
		}
		if !ok || times != wantTimes {
			return nil, fmt.Errorf("%w: a node needs one searched resource, one time slot unless its kind is not time-bounded (then none), and at most one quantity and one party slot", errCandidateNodes)
		}
		if !node.Unbounded {
			if node.TimeToleranceSeconds, ok = timeTolerance(ranking, fields); !ok {
				return nil, fmt.Errorf("%w: no temporal tolerance for the time field", errCandidateNodes)
			}
		}
		if node.AmountSlot != "" {
			if node.AmountToleranceBP, ok = quantityTolerance(ranking, fields); !ok {
				return nil, fmt.Errorf("%w: no tolerance for the quantity field", errCandidateNodes)
			}
		}
		d := n.Disambiguation
		if d.OptionsKey == "" || d.MaxCandidates < 1 || len(d.Order) == 0 {
			return nil, fmt.Errorf("%w: the node's disambiguation is incomplete", errCandidateNodes)
		}
		order := make([]decide.AttributeSpec, 0, len(d.Order))
		for _, a := range d.Order {
			order = append(order, decide.AttributeSpec{Name: a.Name, QuestionKey: a.QuestionKey, LabelTemplate: renderedLabel})
		}
		node.MaxRaw, node.Fields, node.Permitted, node.Expected = ranking.MaxRaw, fields, permitted, maps.Clone(d.PartyMatcher.Expected)
		node.Disambiguation = intake.Disambiguation{Floor: int64(floor), MaxCandidates: d.MaxCandidates, MaxDigitRun: maxDigitRun, OptionsKey: d.OptionsKey, AttributeOrder: order, AnswerWords: d.AnswerWords}
		if d.AutoMargin != nil { // A1297: the node's own margin, read exactly; a margin that is not a share of one is an error, never a default
			margin, ok := toBasisPoints(d.AutoMargin.String())
			if !ok {
				return nil, fmt.Errorf("%w: the node's auto-resolve margin is not a share of one", errCandidateNodes)
			}
			node.AutoResolve, node.AutoResolveMarginBP = true, margin
		}
		nodes[n.ID] = node
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("%w: no node ranks candidates", errCandidateNodes)
	}
	return nodes, nil
}

// slotsOf picks the node's slots by their type and counts its time slots. Two slots of one type is not a choice the core makes.
func slotsOf(slots []nodeSlot) (trustport.CandidateNode, int, bool) {
	var n trustport.CandidateNode
	count := map[string]int{}
	for _, s := range slots {
		switch {
		case s.Type == "Resource" && s.Resolution == searchResolution:
			n.ReferenceSlot, n.ResourceKind = s.Name, s.ResourceKind
		case s.Type == "TimeRef":
			n.TimeSlot = s.Name
		case s.Type == "Quantity":
			n.AmountSlot = s.Name
		case s.Type == "Party":
			n.PartySlot = s.Name
		default:
			continue
		}
		count[s.Type]++
	}
	return n, count["TimeRef"], count["Resource"] == 1 && count["Quantity"] <= 1 && count["Party"] <= 1
}

// timeTolerance is the pack's tolerance for the time field. A ranking with no temporal feature on it declares none and widens nothing (0); a temporal feature that has no seconds is not usable.
func timeTolerance(r nodeRanking, fields candidatefields.Table) (int, bool) {
	key, ok := fields.Key(sourceread.RoleOccurredAt)
	for _, f := range r.Features {
		if ok && f.Kind == featureTemporal && f.Field == key {
			if f.ToleranceSeconds == nil {
				return 0, false
			}
			return *f.ToleranceSeconds, true
		}
	}
	return 0, true
}

// quantityTolerance is the pack's tolerance for the quantity field, in basis points. A ranking with no tolerance feature on it declares none and widens nothing (0); a feature whose ratio is
// not exact is not usable.
func quantityTolerance(r nodeRanking, fields candidatefields.Table) (int, bool) {
	key, ok := fields.Key(sourceread.RoleQuantityMinor)
	for _, f := range r.Features {
		if ok && f.Kind == featureTolerance && f.Field == key {
			return toBasisPoints(f.ToleranceRatio)
		}
	}
	return 0, true
}

// toBasisPoints reads a decimal share of one, exactly. A share finer than a basis point, or over one, is refused rather than rounded.
func toBasisPoints(s string) (int, bool) {
	if !packDecimal.MatchString(s) {
		return 0, false
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return 0, false
	}
	r.Mul(r, big.NewRat(basisPoints, 1))
	if !r.IsInt() || r.Num().Cmp(big.NewInt(basisPoints)) > 0 {
		return 0, false
	}
	return int(r.Num().Int64()), true
}
