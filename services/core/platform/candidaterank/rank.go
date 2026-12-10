package candidaterank

import (
	"errors"
	"math/big"
	"regexp"
	"sort"
	"time"
)

// UnitBP is one whole in basis points: a feature of 10000 is a full match, a score of 10000 the best there is.
const UnitBP int64 = 10000

var (
	// ErrConfig is returned for a configuration that is not usable, and by a zero Config: nothing ranks without a validated one (AGENT-16).
	ErrConfig = errors.New("candidaterank: the configuration is not usable")
	// ErrCandidates is returned for a candidate set or a target that cannot be ranked: nothing is guessed (A332).
	ErrCandidates = errors.New("candidaterank: the candidates or the target are not usable")
	// ErrNumber is returned by ParseBP for text that is not an exact number of basis points.
	ErrNumber = errors.New("candidaterank: not an exact number of basis points")
)

// Kind is how one declared feature compares a candidate with what the customer described. The set is closed; which features exist, their ids and their weights are pack data.
type Kind string

const (
	// KindTolerance ramps a quantity from a full match at the exact value down to nothing at the tolerance; another unit is nothing.
	KindTolerance Kind = "tolerance"
	// KindExact is a yes-or-no fact of the candidate, compared with the wanted answer (yes when none is wanted).
	KindExact Kind = "exact"
	// KindAlias is the share the caller's matcher gave the candidate's party. The matcher is not part of this package.
	KindAlias Kind = "alias"
	// KindTemporal is a full match inside the wanted window, ramping to nothing at the tolerance outside it.
	KindTemporal Kind = "temporal"
	// KindCategorical is equality with a wanted label.
	KindCategorical Kind = "categorical"
)

// featureID is the shape of a declared id. An id names a value in the Record, so no free text passes.
var featureID = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)

// Feature is one declared feature: its id, its kind, its weight in basis points and, for the kinds that have one, its tolerance.
type Feature struct {
	ID       string
	Kind     Kind
	WeightBP int64
	// ToleranceBP is the tolerance of a KindTolerance feature as a share of the wanted quantity, in basis points.
	ToleranceBP int64
	// ToleranceSeconds is how far outside the window a KindTemporal feature may be and still score above 0, in seconds.
	ToleranceSeconds int64
}

// Config is everything the ranker needs, all of it pack data: there is no default for any part. FloorBP and MarginBP are the two thresholds of the auto-resolve rule.
type Config struct {
	// Features are the pack's declared features, in the pack's order. Their weights total UnitBP exactly.
	Features []Feature
	// FloorBP is the absolute floor: the top score must reach it (at or above), and a candidate counts as above the floor at or above it.
	FloorBP int64
	// MarginBP is the least gap between the top score and the second (at or above) for the top to resolve on its own.
	MarginBP int64
	// MaxAboveFloor is the most candidates above the floor before the set is too many (more than this is TOO_MANY_CANDIDATES).
	MaxAboveFloor int
	// MaxRaw is the pack's bound on candidates to rank.
	MaxRaw int
}

// Validate refuses a Config that is not usable. The zero Config is not usable.
func (c Config) Validate() error {
	var total int64
	seen := make(map[string]bool, len(c.Features))
	for _, f := range c.Features {
		switch f.Kind {
		case KindTolerance, KindExact, KindAlias, KindTemporal, KindCategorical:
		default:
			return ErrConfig
		}
		if !featureID.MatchString(f.ID) || seen[f.ID] || f.WeightBP < 0 || f.WeightBP > UnitBP || f.ToleranceBP < 0 || f.ToleranceBP > UnitBP || f.ToleranceSeconds < 0 {
			return ErrConfig
		}
		seen[f.ID] = true
		total += f.WeightBP
	}
	if total != UnitBP {
		return ErrConfig
	}
	if c.FloorBP < 0 || c.FloorBP > UnitBP || c.MarginBP < 0 || c.MarginBP > UnitBP {
		return ErrConfig
	}
	if c.MaxAboveFloor < 1 || c.MaxRaw < 1 {
		return ErrConfig
	}
	return nil
}

// Value is what one candidate has for one feature. Only the member the feature's kind reads is used; an absent one scores 0.
type Value struct {
	Quantity *Quantity
	Instant  time.Time
	ShareBP  int64
	Flag     *bool
	Label    *string
}

// Candidate is one masked candidate with its value for each declared feature, by feature id.
type Candidate struct {
	ID string
	// OccurredAt orders candidates of equal score (the newer first).
	OccurredAt time.Time
	Values     map[string]Value
	// ResourceRef is the candidate's opaque resource reference (`<vertical>.<kind>:<id>`, as in the candidates read). It takes no part in the score; the payload names it as the resolved target
	// of an AUTO_RESOLVED set (A725). It may be empty; a value that is not a reference is refused.
	ResourceRef string
}

// resourceRefShape is common.v1 ResourceRef. A reference of any other shape could carry a name or free text into the Record, so Rank refuses it.
var resourceRefShape = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*:[A-Za-z0-9_.-]{1,64}\z`)

// Wanted is what the customer described for one feature. Only the member the feature's kind reads is used.
type Wanted struct {
	Quantity *Quantity
	Window   *Window
	Flag     *bool
	Label    *string
}

// Target is what the customer described, by feature id. A feature the customer did not describe is absent, and its comparator says what that scores.
type Target struct {
	Wanted map[string]Wanted
}

// Context holds the two facts from outside the ranking that stop an auto-resolve.
type Context struct {
	MaterialFlag  bool
	KeySlotLowASR bool
}

// FeatureValue is one feature's score for one candidate, in basis points.
type FeatureValue struct {
	ID string
	BP int64
}

// Features are the feature scores of one candidate, in the pack's order.
type Features []FeatureValue

// Of is the score of the feature with this id; 0 when there is none.
func (f Features) Of(id string) int64 {
	for _, v := range f {
		if v.ID == id {
			return v.BP
		}
	}
	return 0
}

// State is what the ranking found. It is a proposal: ranking never allows, clarifies or escalates.
type State string

const (
	NoCandidates      State = "NO_CANDIDATES"
	AutoResolved      State = "AUTO_RESOLVED"
	Ambiguous         State = "AMBIGUOUS"
	TooManyCandidates State = "TOO_MANY_CANDIDATES"
)

// Why is a rule that kept the top candidate from resolving on its own.
type Why string

const (
	TieAtTop          Why = "TIE_AT_TOP"
	MarginNotMet      Why = "MARGIN_NOT_MET"
	BelowFloor        Why = "BELOW_FLOOR"
	MaterialFlag      Why = "MATERIAL_FLAG"
	LowASRConfidence  Why = "LOW_ASR_CONFIDENCE"
	TooManyAboveFloor Why = "TOO_MANY_ABOVE_FLOOR"
)

// Scored is one candidate's score in basis points, with the feature values it was made from (REQ-AMB-003: scores and feature values are recorded).
type Scored struct {
	ID       string
	ScoreBP  int64
	Features Features
}

// Resolution is the result. Ranked is in presentation order: score, then the newer time, then the ID (REQ-AMB-004); an order never breaks a tie for resolving.
type Resolution struct {
	State       State
	Ranked      []Scored
	TopBP       int64
	SecondBP    int64
	MarginBP    int64
	AboveFloor  int
	WhyNot      []Why
	ResolvedID  string
	ResolvedRef string
}

// scaledScore is the exact weighted sum of the features, unrounded: the sum of weight x feature, each in basis points, so it is the score in basis points times UnitBP (an integer, at
// most UnitBP x UnitBP). The margin, the floor and the tie are decided on it and never on a floored score (A566).
func (c Config) scaledScore(values Features) int64 {
	var sum int64
	for _, f := range c.Features {
		sum += f.WeightBP * values.Of(f.ID)
	}
	return sum
}

// ScoreBP is the weighted sum of the features, floored once to a whole basis point: the score as it is reported. It is not what a threshold is compared with (A566).
func (c Config) ScoreBP(values Features) int64 {
	return c.scaledScore(values) / UnitBP
}

// ramp is the share of UnitBP left when `distance` of `tolerance` is used up: UnitBP at distance 0, falling in a straight line to 0 at the tolerance, floored; 0 beyond it and when
// there is no tolerance. Both arguments are non-negative and are widened, so that no product overflows.
func ramp(distance, tolerance *big.Int) int64 {
	if distance.Sign() == 0 {
		return UnitBP
	}
	if tolerance.Sign() <= 0 || distance.Cmp(tolerance) >= 0 {
		return 0
	}
	left := new(big.Int).Sub(tolerance, distance)
	left.Mul(left, big.NewInt(UnitBP))
	return left.Quo(left, tolerance).Int64()
}

// score is one feature of one candidate: the comparator of the feature's kind.
func (f Feature) score(w Wanted, v Value) int64 {
	switch f.Kind {
	case KindTolerance:
		if v.Quantity == nil {
			return 0
		}
		return QuantityTolerance(w.Quantity, *v.Quantity, f.ToleranceBP)
	case KindTemporal:
		if v.Instant.IsZero() {
			return 0
		}
		return TimeWindow(w.Window, v.Instant, f.ToleranceSeconds)
	case KindAlias:
		return v.ShareBP
	case KindExact:
		return BooleanMatch(w.Flag, v.Flag)
	case KindCategorical:
		return EnumEquality(w.Label, v.Label)
	}
	return 0
}

// FeaturesOf compares one candidate with the target, feature by feature, in the pack's order.
func (c Config) FeaturesOf(t Target, cand Candidate) Features {
	out := make(Features, 0, len(c.Features))
	for _, f := range c.Features {
		out = append(out, FeatureValue{ID: f.ID, BP: f.score(t.Wanted[f.ID], cand.Values[f.ID])})
	}
	return out
}

func (t Target) usable() bool {
	for _, w := range t.Wanted {
		if (w.Quantity != nil && w.Quantity.Minor < 0) || (w.Window != nil && w.Window.To.Before(w.Window.From)) {
			return false
		}
	}
	return true
}

func (cand Candidate) usable() bool {
	for _, v := range cand.Values {
		if (v.Quantity != nil && v.Quantity.Minor < 0) || v.ShareBP < 0 || v.ShareBP > UnitBP {
			return false
		}
	}
	return !cand.OccurredAt.IsZero() && (cand.ResourceRef == "" || resourceRefShape.MatchString(cand.ResourceRef))
}

// Rank scores every candidate and applies the auto-resolve rule: exactly one candidate with the top score; top minus second at or above MarginBP (the second is 0 for a single
// candidate); top at or above FloorBP; no material flag and no low ASR confidence. More than MaxAboveFloor candidates at or above the floor is TOO_MANY_CANDIDATES, whatever else
// holds. A566: the tie, the margin and the floor are compared in exact scaled-integer arithmetic on the unrounded sums, never on floored scores (9000.00 against 5500.25 is a margin of
// 3499.75 and does not resolve, although the floored scores differ by exactly 3500); floor division is applied only to the scores that are reported, so the reported margin is the
// floor of the exact margin. The input is not changed and the result shares nothing with it. The order of the rows changes nothing.
func (c Config) Rank(cands []Candidate, t Target, ctx Context) (Resolution, error) {
	if err := c.Validate(); err != nil {
		return Resolution{}, err
	}
	if len(cands) > c.MaxRaw || !t.usable() {
		return Resolution{}, ErrCandidates
	}
	seen := make(map[string]bool, len(cands))
	type row struct {
		id       string
		scaled   int64
		at       time.Time
		features Features
		ref      string
	}
	rows := make([]row, 0, len(cands))
	for _, cand := range cands {
		if cand.ID == "" || seen[cand.ID] || !cand.usable() {
			return Resolution{}, ErrCandidates
		}
		seen[cand.ID] = true
		f := c.FeaturesOf(t, cand)
		rows = append(rows, row{id: cand.ID, scaled: c.scaledScore(f), at: cand.OccurredAt, features: f, ref: cand.ResourceRef})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].scaled != rows[j].scaled {
			return rows[i].scaled > rows[j].scaled
		}
		if !rows[i].at.Equal(rows[j].at) {
			return rows[i].at.After(rows[j].at)
		}
		return rows[i].id < rows[j].id
	})
	res := Resolution{Ranked: make([]Scored, 0, len(rows))}
	floorScaled, marginScaled := c.FloorBP*UnitBP, c.MarginBP*UnitBP
	for _, r := range rows {
		res.Ranked = append(res.Ranked, Scored{ID: r.id, ScoreBP: r.scaled / UnitBP, Features: r.features})
		if r.scaled >= floorScaled {
			res.AboveFloor++
		}
	}
	if len(rows) == 0 {
		res.State = NoCandidates
		return res, nil
	}
	topScaled := rows[0].scaled
	var secondScaled int64
	if len(rows) > 1 {
		secondScaled = rows[1].scaled
	}
	res.TopBP, res.SecondBP, res.MarginBP = topScaled/UnitBP, secondScaled/UnitBP, (topScaled-secondScaled)/UnitBP
	if len(rows) > 1 && topScaled == secondScaled {
		res.WhyNot = append(res.WhyNot, TieAtTop)
	}
	if topScaled-secondScaled < marginScaled {
		res.WhyNot = append(res.WhyNot, MarginNotMet)
	}
	if topScaled < floorScaled {
		res.WhyNot = append(res.WhyNot, BelowFloor)
	}
	if ctx.MaterialFlag {
		res.WhyNot = append(res.WhyNot, MaterialFlag)
	}
	if ctx.KeySlotLowASR {
		res.WhyNot = append(res.WhyNot, LowASRConfidence)
	}
	if res.AboveFloor > c.MaxAboveFloor {
		res.WhyNot = append(res.WhyNot, TooManyAboveFloor)
	}
	switch {
	case res.AboveFloor > c.MaxAboveFloor:
		res.State = TooManyCandidates
	case len(res.WhyNot) > 0:
		res.State = Ambiguous
	default:
		res.State = AutoResolved
		res.ResolvedID = rows[0].id
		res.ResolvedRef = rows[0].ref
	}
	return res, nil
}
