package trustport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/candidaterank"
	"github.com/Noemai-org/noema/services/core/platform/ceilings"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
	"github.com/Noemai-org/noema/services/core/trust/decide"
	"github.com/Noemai-org/noema/services/core/trust/intake"
	"github.com/Noemai-org/noema/services/core/understanding/intentstore"
)

// Candidates is the adapter of the intake's T7 read (intake.Candidates; PERD 23.3; ruling A329). For an intent whose reference slot is not resolved it reads the candidates through
// the principal-scoped candidates read (REQ-CTX-006: candidates-request.v2 in, candidates-response.v3 out) as the session's tenant and principal, has them scored and labelled by
// two ports, and answers them with the pack's disambiguation data. It decides nothing: Trust sorts, floors and asks (INV-01), and the pack, not this file, holds every number
// (INV-14, AGENT-16). The adapter is one tenant's (A320: one instance per tenant); a session of another tenant is refused before anything is read (INV-11).
//
// Every error has fixed text and carries no row, no ID of another principal and no word of the user (AGENT-13); the cause stays reachable through errors.Is and errors.As.
// An error is never an empty list: only a search that ran and found nothing answers with no candidates (REQ-AMB-002).

// Errors of the adapter. Callers compare with errors.Is. ErrSession, ErrConfig and ErrBadAnswer are the package's own (port.go); these are the candidate read's.
var (
	// ErrCandidatesDeadline is returned for a context with no deadline (AGENT-16).
	ErrCandidatesDeadline = errors.New("trustport: the candidates read needs a context with a deadline")
	// ErrCandidatesTenant is returned for a session of another tenant than the adapter's (INV-11).
	ErrCandidatesTenant = errors.New("trustport: the session is not of this adapter's tenant")
	// ErrCandidatesIntent is the one answer for an intent that is not the session's: another tenant's, another principal's, one that does not exist, one the store cannot give, and
	// one whose document is not usable (REQ-TRU-003).
	ErrCandidatesIntent = errors.New("trustport: the intent is not usable for this session")
	// ErrCandidatesNotNeeded is returned for an intent that needs no candidates: its node has no candidate data in the pack, or its reference slot is already resolved.
	ErrCandidatesNotNeeded = errors.New("trustport: the intent needs no candidates")
	// ErrCandidatesNoWindow is returned when the intent gives no usable time window. Nothing is read (REQ-AMB-002).
	ErrCandidatesNoWindow = errors.New("trustport: the intent gives no time window to search")
	// ErrCandidatesIncomplete is returned when a search with no time window reaches its cap: there may be more, so what came back is not the list, and one row in it is not the single match (A1187(3)).
	ErrCandidatesIncomplete = errors.New("trustport: the candidates search reached its bound and is incomplete")
	// ErrCandidatesRead is returned when the candidates read fails.
	ErrCandidatesRead = errors.New("trustport: the candidates could not be read")
	// ErrCandidatesRank is returned when the ranking or the labelling port fails.
	ErrCandidatesRank = errors.New("trustport: the candidates could not be scored or labelled")
)

// candidatesError is an error whose text is its kind's alone. The cause is kept for errors.Is and errors.As and never printed.
type candidatesError struct{ kind, cause error }

func (e *candidatesError) Error() string { return e.kind.Error() }
func (e *candidatesError) Unwrap() error { return e.cause }
func (e *candidatesError) Is(target error) bool {
	return target == e.kind || (e.kind == ErrCandidatesNotNeeded && target == intake.ErrCandidatesNotNeeded)
}

func refuseCandidates(kind, cause error) error { return &candidatesError{kind: kind, cause: cause} }

// CandidateReader is the principal-scoped candidates read (REQ-CTX-006), in its contract's own types. The real one is built in evidence (the orchestrator area may not import the
// adapters); this package never reaches an enterprise system.
type CandidateReader interface {
	Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error)
}

// UnboundedCandidateReader is the same read for a resource kind the pack marks as not time-bounded (A1184): candidates-request.v3, which has no window. It is held to the session's
// tenant and principal as the windowed read is.
type UnboundedCandidateReader interface {
	ReadUnbounded(ctx context.Context, req contracts.CandidatesRequestV3) (contracts.CandidatesResponseV3, error)
}

// CandidateIntents reads one stored intent as the adapter's tenant; intentstore.Reader is the real one.
type CandidateIntents interface {
	Get(ctx context.Context, intentID string, version int) (intentstore.Admitted, error)
}

// CandidateSearch is what the ranking port gets besides the candidates: the intent's own terms, not the widened ones the search used. The surface form is the user's text:
// data, never an instruction (AGENT-09), bounded to the contract's length.
type CandidateSearch struct {
	From, To            time.Time
	HasAmount           bool
	AmountMinor         int64
	Unit                string
	CounterpartySurface string
	// Expected is the node's declared expected value for each pack attribute (the value the intent expects of a candidate), by attribute name. A categorical feature reads its wanted label from
	// it; an attribute with no entry has none and scores 0.
	Expected map[string]string
}

// CandidateScore is the score of one candidate in basis points (0 to 10000), the unit of the pack's floor.
type CandidateScore struct {
	CandidateID string
	ScoreBP     int64
}

// CandidateRanker scores candidates by the pack's weights (REQ-AMB-003). It has no default: an adapter without one is not built. It must answer one score for each candidate.
type CandidateRanker interface {
	Rank(ctx context.Context, terms CandidateSearch, rows []contracts.CandidatesResponseV3Candidate) ([]CandidateScore, error)
}

// ResolveThresholds are the pack's thresholds of the auto-resolve rule, handed to the ranking port for one call (A1297): none is held by the port.
type ResolveThresholds struct {
	FloorBP, MarginBP int64
	MaxAboveFloor     int
	MaxRaw            int
}

// CandidateResolver is what a ranking port implements to apply the pack's auto-resolve rule to the candidates (candidaterank.Config.Rank). A port that does not is never asked, and a node
// is then not checked against Trust's ranking.
type CandidateResolver interface {
	Resolve(ctx context.Context, terms CandidateSearch, rows []contracts.CandidatesResponseV3Candidate, th ResolveThresholds) (candidaterank.Resolution, error)
}

// CandidateLabel is the pre-formatted, masked text of one candidate: Display for OPTIONS mode and the value of each askable attribute (REQ-AMB-004).
type CandidateLabel struct {
	Display string
	Attrs   map[string]string
}

// CandidateLabeller makes labels from the pack's templates and the masked candidate. It has no default. The adapter checks what it returns.
type CandidateLabeller interface {
	Label(c contracts.CandidatesResponseV3Candidate) (CandidateLabel, error)
}

// CandidateNode is the pack's data for one intent node that needs candidates. The composition fills it from the pack; nothing in it is held here.
type CandidateNode struct {
	// ReferenceSlot is the slot of type Resource that candidate search resolves; TimeSlot, AmountSlot and PartySlot are the slots the search reads (AmountSlot and PartySlot
	// may be empty). ResourceKind is the pack's `<vertical>.<kind>` of the resource.
	ReferenceSlot, ResourceKind, TimeSlot, AmountSlot, PartySlot string
	// Unbounded is set only when the pack marks the resource kind `time_bounded: false` (A1184). Such a node has no TimeSlot and its search no window. The zero value is time-bounded.
	Unbounded bool
	// MaxRaw is the pack's bound on raw candidates (at most the contract's twenty).
	MaxRaw int
	// TimeToleranceSeconds and AmountToleranceBP are the pack's tolerances; the amount one is in basis points.
	TimeToleranceSeconds int
	AmountToleranceBP    int
	// Permitted is, for each closed field of a candidate, the values the pack declares for it (its `candidate_features` rows that carry values), by field name. A candidate with any other
	// value refuses the whole answer. At least one field is declared.
	Permitted map[string][]string
	// Expected is the node's `disambiguation.party_matcher.expected_values` (A905): for a pack attribute, the value the node's intent expects of a candidate. It reaches the ranking as the
	// wanted label of the categorical feature that reads the attribute. Empty when the node declares none.
	Expected map[string]string
	// Fields is the pack's candidate field table (A1108): the search asks, and the answer is checked, under the names the pack gives each source role. A table with no field for a role
	// the search needs is ErrConfig.
	Fields candidatefields.Table
	// Disambiguation is the pack's data for T7, with the floor in basis points.
	Disambiguation intake.Disambiguation
	// AutoResolve is set when the node's `disambiguation.auto_resolve_margin` is in the pack; AutoResolveMarginBP is that margin in basis points. With it the adapter applies the pack's
	// auto-resolve rule (A1297). Without it nothing is ranked for auto-resolve.
	AutoResolve         bool
	AutoResolveMarginBP int
}

// CandidatesConfig is everything the adapter needs. None of it has a default.
type CandidatesConfig struct {
	TenantID string
	Intents  CandidateIntents
	Reader   CandidateReader
	Ranker   CandidateRanker
	Labeller CandidateLabeller
	// Nodes is the pack's candidate data by intent node ID.
	Nodes map[string]CandidateNode
}

// Candidates implements intake.Candidates for one tenant. The zero value refuses every call.
type Candidates struct {
	tenantID string
	intents  CandidateIntents
	reader   CandidateReader
	ranker   CandidateRanker
	labeller CandidateLabeller
	nodes    map[string]CandidateNode
	ready    bool
}

var _ intake.Candidates = Candidates{}

const (
	// candBPUnit is a whole in basis points. candMaxRaw is the contract's maxItems of candidates-response. candMaxSurfaceRunes is the contract's maxLength of a party's
	// surface text. candMaxMinor is the contract's MinorAmount maximum. candSchemaVersion is the version of the request this adapter sends.
	candBPUnit          = 10_000
	candMaxRaw          = 20
	candMaxSurfaceRunes = 64
	candMaxMinor        = 9007199254740991
	candSchemaVersion   = "2.0"
	// candWindowlessVersion is the version of the request of a search with no window (candidates-request.v3).
	candWindowlessVersion = "3.0"
	candValuePlaceholder  = "{value}"
	// The two filter kinds of candidates-request.v2 this adapter asks with.
	candFilterWindow = "WINDOW"
	candFilterRange  = "RANGE"
	candFilterText   = "TEXT"
)

var (
	candTenantShape    = regexp.MustCompile(`\Aten_[0-9A-Za-z]{2,32}\z`)
	candPrincipalShape = regexp.MustCompile(`\Ausr_[0-9A-Za-z]{2,32}\z`)
	candCorrShape      = regexp.MustCompile(`\Acorr_[0-9A-Za-z]{2,32}\z`)
	candIDShape        = regexp.MustCompile(`\Acand_[0-9A-Za-z]{2,32}\z`)
	candSlotShape      = regexp.MustCompile(`\A[a-z][a-z0-9_]{0,63}\z`)
	candKindShape      = regexp.MustCompile(`\A[a-z][a-z0-9]*\.[a-z][a-z0-9_]*\z`)
	candRefIDShape     = regexp.MustCompile(`\A[A-Za-z0-9_.-]{1,64}\z`)
	// candVersionShape is the answer's schema version: major.minor (common.v1.json SchemaVersion). This adapter implements major 3 of candidates-response, so a later minor of 3 is
	// accepted (additive by the contract's rule) and any other major is refused whole, because its shape is not the one checked here.
	candVersionShape = regexp.MustCompile(`\A3\.[0-9]+\z`)
	candInstantShape = regexp.MustCompile(`\A[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z\z`)
)

// NewCandidates builds the adapter. A missing part, a tenant or an ID off its shape, or pack data that is not usable (a floor below the platform's, more candidates in a question
// or a longer digit run than the platform allows, a question with no key, a bound over the contract's) is ErrConfig. The pack's data is copied: a later edit by the caller changes
// nothing here.
func NewCandidates(cfg CandidatesConfig) (Candidates, error) {
	if !candTenantShape.MatchString(cfg.TenantID) || cfg.Intents == nil || cfg.Reader == nil || cfg.Ranker == nil || cfg.Labeller == nil || len(cfg.Nodes) == 0 {
		return Candidates{}, ErrConfig
	}
	nodes := make(map[string]CandidateNode, len(cfg.Nodes))
	for id, n := range cfg.Nodes {
		if _, windowless := cfg.Reader.(UnboundedCandidateReader); id == "" || !n.usable() || (n.Unbounded && !windowless) {
			return Candidates{}, ErrConfig
		}
		n.Disambiguation = candCloneDisambiguation(n.Disambiguation)
		n.Permitted = candClonePermitted(n.Permitted)
		nodes[id] = n
	}
	return Candidates{tenantID: cfg.TenantID, intents: cfg.Intents, reader: cfg.Reader, ranker: cfg.Ranker, labeller: cfg.Labeller, nodes: nodes, ready: true}, nil
}

func (n CandidateNode) usable() bool {
	if n.Unbounded && (n.TimeSlot != "" || n.TimeToleranceSeconds != 0) {
		return false
	}
	slots := []string{n.ReferenceSlot}
	if !n.Unbounded {
		slots = append(slots, n.TimeSlot)
	}
	for _, s := range []string{n.AmountSlot, n.PartySlot} {
		if s != "" {
			slots = append(slots, s)
		}
	}
	seen := map[string]bool{}
	for _, s := range slots {
		if !candSlotShape.MatchString(s) || seen[s] {
			return false
		}
		seen[s] = true
	}
	switch {
	case !candKindShape.MatchString(n.ResourceKind),
		n.MaxRaw < 1 || n.MaxRaw > candMaxRaw,
		n.TimeToleranceSeconds < 0 || n.TimeToleranceSeconds > int(math.MaxInt64/int64(time.Second)),
		n.AmountToleranceBP < 0 || n.AmountToleranceBP > candBPUnit,
		n.AutoResolveMarginBP < 0 || n.AutoResolveMarginBP > candBPUnit || (!n.AutoResolve && n.AutoResolveMarginBP != 0):
		return false
	}
	return n.searchable() && candPermittedUsable(n.Permitted) && candDisambiguationUsable(n.Disambiguation)
}

// searchable says that the table has a field the search can ask for the time by (unless the kind is not time-bounded) and, when the node reads a quantity, one it can ask for the quantity by (A1108). Without them the search
// could only be made wider than the intent asked, so the node is not built.
func (n CandidateNode) searchable() bool {
	asks := func(role sourceread.SourceRole, filter string) bool {
		key, ok := n.Fields.Key(role)
		if !ok {
			return false
		}
		f, ok := n.Fields.Field(key)
		return ok && f.Filter == filter
	}
	return (n.Unbounded || asks(sourceread.RoleOccurredAt, candFilterWindow)) && (n.AmountSlot == "" || asks(sourceread.RoleQuantityMinor, candFilterRange))
}

// candPermittedUsable says that the pack declares at least one closed field and no field with an empty set or an empty value.
func candPermittedUsable(permitted map[string][]string) bool {
	for field, values := range permitted {
		if field == "" || len(values) == 0 || slices.Contains(values, "") {
			return false
		}
	}
	return len(permitted) > 0
}

func candClonePermitted(permitted map[string][]string) map[string][]string {
	out := make(map[string][]string, len(permitted))
	for field, values := range permitted {
		out[field] = slices.Clone(values)
	}
	return out
}

// candDisambiguationUsable says whether the pack's data for T7 can be passed on as it is: the intake refuses a value above a ceiling at every call, and this refuses it once, when the
// adapter is built.
func candDisambiguationUsable(d intake.Disambiguation) bool {
	if d.Floor < ceilings.MinAmbiguityAbsoluteFloorBP || d.Floor > candBPUnit || d.MaxCandidates < 1 || d.MaxCandidates > ceilings.MaxClarificationOptions ||
		d.MaxDigitRun < 0 || d.MaxDigitRun > ceilings.MaxLabelDigitRun || d.OptionsKey == "" || len(d.AttributeOrder) == 0 {
		return false
	}
	names := map[string]bool{}
	for _, a := range d.AttributeOrder {
		if a.Name == "" || a.QuestionKey == "" || !strings.Contains(a.LabelTemplate, candValuePlaceholder) || names[a.Name] {
			return false
		}
		names[a.Name] = true
	}
	return !slices.ContainsFunc(d.AnswerWords, func(w string) bool { return !decide.IsAnswerWord(w) })
}

func candCloneDisambiguation(d intake.Disambiguation) intake.Disambiguation {
	d.AttributeOrder = append([]decide.AttributeSpec(nil), d.AttributeOrder...)
	d.AnswerWords = slices.Clone(d.AnswerWords)
	return d
}

// ScopedCandidates is the T7 read. Nothing is read until the context has a deadline, the tenant and the principal are the session's and of the contract's shape, the intent is the
// session's and needs candidates, and the intent gives a time window (unless the pack marks the resource kind as not time-bounded).
func (c Candidates) ScopedCandidates(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return c.scoped(ctx, tenantID, principalID, a, false)
}

// RankResolved is the same read for an intent whose reference slot Understanding marked RESOLVED (A1297; intake.ResolvedRanker): Trust ranks the scoped candidates itself, with the pack's features,
// floor and margin, and holds the model's reference to the result. A node with no auto-resolve margin in the pack, or a ranking port that cannot resolve, has nothing to check: ErrCandidatesNotNeeded.
func (c Candidates) RankResolved(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent) (intake.TargetCandidates, error) {
	return c.scoped(ctx, tenantID, principalID, a, true)
}

func (c Candidates) scoped(ctx context.Context, tenantID, principalID string, a intake.AdmittedIntent, resolved bool) (intake.TargetCandidates, error) {
	none := intake.TargetCandidates{}
	if !c.ready {
		return none, ErrConfig
	}
	if _, ok := ctx.Deadline(); !ok {
		return none, ErrCandidatesDeadline
	}
	if !candTenantShape.MatchString(tenantID) || !candPrincipalShape.MatchString(principalID) {
		return none, ErrSession
	}
	if tenantID != c.tenantID {
		return none, ErrCandidatesTenant
	}
	if a.TenantID != tenantID || a.PrincipalID != principalID || a.IntentID == "" || a.Version < 1 || !candCorrShape.MatchString(a.CorrelationID) {
		return none, refuseCandidates(ErrCandidatesIntent, nil)
	}
	node, ok := c.nodes[a.IntentNode]
	if !ok {
		return none, refuseCandidates(ErrCandidatesNotNeeded, nil)
	}
	st, present := a.View.RequiredSlots[node.ReferenceSlot]
	if !present || (st == decide.SlotResolved) != resolved {
		return none, refuseCandidates(ErrCandidatesNotNeeded, nil)
	}
	resolver, canResolve := c.ranker.(CandidateResolver)
	if resolved && (!canResolve || !node.AutoResolve) {
		return none, refuseCandidates(ErrCandidatesNotNeeded, nil)
	}
	stored, err := c.intents.Get(ctx, a.IntentID, a.Version)
	if err != nil {
		return none, refuseCandidates(ErrCandidatesIntent, err)
	}
	if stored.TenantID != tenantID || stored.IntentID != a.IntentID || stored.Version != a.Version || stored.IntentNode != a.IntentNode || stored.CorrelationID != a.CorrelationID {
		return none, refuseCandidates(ErrCandidatesIntent, nil)
	}
	tm, err := candReadTerms(stored.JSON, principalID, node)
	if err != nil {
		return none, err
	}
	tm.search.Expected = maps.Clone(node.Expected) // a copy: the ranker may not change the pack's own data
	req, err := candSearchRequest(tenantID, principalID, a.CorrelationID, node, tm)
	if err != nil {
		return none, refuseCandidates(ErrCandidatesRead, err)
	}
	resp, err := c.read(ctx, req, node)
	if err != nil {
		return none, refuseCandidates(ErrCandidatesRead, err)
	}
	rows, err := candCheckAnswer(resp, req, node)
	if err != nil {
		return none, err
	}
	if node.Unbounded && len(rows) >= node.MaxRaw {
		return none, refuseCandidates(ErrCandidatesIncomplete, nil)
	}
	ranked, err := c.rankAndLabel(ctx, tm.search, rows, node)
	if err != nil {
		return none, err
	}
	out := intake.TargetCandidates{Disambiguation: candCloneDisambiguation(node.Disambiguation), Ranked: ranked, Refs: make(map[string]string, len(rows))}
	for _, row := range rows {
		out.Refs[row.CandidateId] = string(row.ResourceRef)
	}
	if canResolve && node.AutoResolve {
		res, err := resolver.Resolve(ctx, tm.search, rows, ResolveThresholds{FloorBP: int64(node.Disambiguation.Floor), MarginBP: int64(node.AutoResolveMarginBP), MaxAboveFloor: node.Disambiguation.MaxCandidates, MaxRaw: node.MaxRaw})
		if err != nil {
			return none, refuseCandidates(ErrCandidatesRank, err)
		}
		out.Resolution, out.ReferenceSlot = &res, node.ReferenceSlot
	}
	return out, nil
}

// read asks the windowed read, or, for a node that is not time-bounded, the windowless one with the same tenant, principal, kind and filters.
func (c Candidates) read(ctx context.Context, req contracts.CandidatesRequestV2, n CandidateNode) (contracts.CandidatesResponseV3, error) {
	if !n.Unbounded {
		return c.reader.Read(ctx, req)
	}
	windowless, ok := c.reader.(UnboundedCandidateReader)
	if !ok {
		return contracts.CandidatesResponseV3{}, ErrConfig
	}
	filters := make(map[string]contracts.CandidatesRequestV3Filter, len(req.Filters))
	for key, f := range req.Filters {
		filters[key] = contracts.CandidatesRequestV3Filter(f)
	}
	return windowless.ReadUnbounded(ctx, contracts.CandidatesRequestV3{SchemaVersion: candWindowlessVersion, TenantId: req.TenantId, CorrelationId: req.CorrelationId,
		PrincipalRef: req.PrincipalRef, ResourceKind: req.ResourceKind, Filters: filters})
}

// candTerms is what the stored intent says about the search, and the range the search will use.
type candTerms struct {
	search           CandidateSearch
	from, to         time.Time // the intent's window widened by the pack's tolerance
	ranged           bool
	rangeLo, rangeHi int64
	currency         string
}

type candStoredSlot struct {
	Type        string          `json:"type"`
	Window      json.RawMessage `json:"window"`
	Value       json.RawMessage `json:"value"`
	Unit        json.RawMessage `json:"unit"`
	SurfaceForm json.RawMessage `json:"surface_form"`
}

// candReadTerms reads only the members the search needs from the stored intent, and proves that it names exactly the session's principal (the database binds the tenant; nothing there
// binds the principal, INV-12). Anything else it cannot read is a refusal, never a guess and never a wider search than the pack's tolerance gives.
func candReadTerms(doc []byte, principalID string, n CandidateNode) (candTerms, error) {
	var d struct {
		Principal struct {
			PrincipalID string `json:"principal_id"`
		} `json:"principal"`
		Slots map[string]json.RawMessage `json:"slots"`
	}
	if json.Unmarshal(doc, &d) != nil || d.Principal.PrincipalID == "" || d.Principal.PrincipalID != principalID {
		return candTerms{}, refuseCandidates(ErrCandidatesIntent, nil)
	}
	slot := func(name string) (s candStoredSlot, present bool, err error) {
		raw, present := d.Slots[name]
		if !present {
			return candStoredSlot{}, false, nil
		}
		if json.Unmarshal(raw, &s) != nil {
			return candStoredSlot{}, true, refuseCandidates(ErrCandidatesIntent, nil)
		}
		return s, true, nil
	}
	var t candTerms
	if !n.Unbounded {
		ts, _, err := slot(n.TimeSlot) // an absent slot is the zero slot, which has no window
		if err != nil {
			return candTerms{}, err
		}
		if len(ts.Window) == 0 {
			return candTerms{}, refuseCandidates(ErrCandidatesNoWindow, &intake.MissingPartError{Slot: n.TimeSlot}) // the person can be asked for it (A1971)
		}
		from, to, ok := candWindow(ts.Window)
		if ts.Type != "TimeRef" || !ok {
			return candTerms{}, refuseCandidates(ErrCandidatesNoWindow, nil)
		}
		t.search.From, t.search.To = from, to
		tol := time.Duration(n.TimeToleranceSeconds) * time.Second
		t.from, t.to = from.Add(-tol), to.Add(tol)
	}
	if n.AmountSlot != "" {
		as, present, err := slot(n.AmountSlot)
		if err != nil {
			return candTerms{}, err
		}
		if present {
			if err := t.readAmount(as, n.AmountToleranceBP, n.Fields); err != nil {
				return candTerms{}, err
			}
		}
	}
	if n.PartySlot != "" {
		ps, present, err := slot(n.PartySlot)
		if err != nil {
			return candTerms{}, err
		}
		if present {
			surface, ok := candText(ps.SurfaceForm)
			if ps.Type != "Party" || !ok || utf8.RuneCountInString(surface) > candMaxSurfaceRunes {
				return candTerms{}, refuseCandidates(ErrCandidatesIntent, nil)
			}
			t.search.CounterpartySurface = surface
		}
	}
	return t, nil
}

// candWindow reads a window of exactly two UTC instants, the first not after the second.
func candWindow(raw json.RawMessage) (from, to time.Time, ok bool) {
	var w []string
	if json.Unmarshal(raw, &w) != nil || len(w) != 2 || !candInstantShape.MatchString(w[0]) || !candInstantShape.MatchString(w[1]) {
		return time.Time{}, time.Time{}, false
	}
	from, err1 := time.Parse(time.RFC3339Nano, w[0])
	to, err2 := time.Parse(time.RFC3339Nano, w[1])
	if err1 != nil || err2 != nil || from.After(to) {
		return time.Time{}, time.Time{}, false
	}
	return from, to, true
}

// candText reads a JSON string and nothing else.
func candText(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// readAmount reads a Quantity slot: a whole positive number of minor units within the contract's bounds, and a unit. The range is the amount widened outward by the pack's
// tolerance, and only for a unit the pack declares in `units[]`; for any other unit the search has no amount filter, which is wider and never narrower.
func (t *candTerms) readAmount(s candStoredSlot, toleranceBP int, fields candidatefields.Table) error {
	qty, err := strconv.ParseInt(string(bytes.TrimSpace(s.Value)), 10, 64)
	unit, unitOK := candText(s.Unit)
	if s.Type != "Quantity" || err != nil || qty < 1 || qty > candMaxMinor || !unitOK || unit == "" {
		return refuseCandidates(ErrCandidatesIntent, nil)
	}
	t.search.HasAmount, t.search.AmountMinor, t.search.Unit = true, qty, unit
	if !fields.HasUnit(unit) {
		return nil
	}
	// Integer arithmetic that rounds the tolerance up: qty*bp/candBPUnit without the overflow of the product.
	bp := int64(toleranceBP)
	spread := qty/candBPUnit*bp + (qty%candBPUnit*bp+candBPUnit-1)/candBPUnit
	t.ranged, t.currency = true, unit
	t.rangeLo, t.rangeHi = qty-spread, min(qty+spread, candMaxMinor) // spread is at most qty: the tolerance is at most one whole
	return nil
}

// candSearchRequest asks under the pack's own field names, found by role (A1108): the window unless the kind is not time-bounded, the quantity's range when the intent gives one. The words said about the other party are never sent.
func candSearchRequest(tenantID, principalID, correlationID string, n CandidateNode, t candTerms) (contracts.CandidatesRequestV2, error) {
	req := contracts.CandidatesRequestV2{
		SchemaVersion: candSchemaVersion, TenantId: contracts.CommonV1TenantId(tenantID), CorrelationId: contracts.CommonV1CorrelationId(correlationID),
		PrincipalRef: contracts.CommonV1PrincipalId(principalID), ResourceKind: n.ResourceKind, Filters: map[string]contracts.CandidatesRequestV2Filter{},
	}
	add := func(role sourceread.SourceRole, filter any) error {
		key, ok := n.Fields.Key(role)
		if !ok {
			return ErrConfig
		}
		raw, err := json.Marshal(filter)
		if err != nil {
			return err
		}
		req.Filters[key] = contracts.CandidatesRequestV2Filter(raw)
		return nil
	}
	var err error
	if !n.Unbounded {
		err = add(sourceread.RoleOccurredAt, struct {
			Kind string `json:"kind"`
			From string `json:"from"`
			To   string `json:"to"`
		}{candFilterWindow, t.from.UTC().Format(time.RFC3339Nano), t.to.UTC().Format(time.RFC3339Nano)})
	}
	if err == nil && t.ranged {
		err = add(sourceread.RoleQuantityMinor, struct {
			Kind string `json:"kind"`
			Min  int64  `json:"min"`
			Max  int64  `json:"max"`
			Unit string `json:"unit"`
		}{candFilterRange, t.rangeLo, t.rangeHi, t.currency})
	}
	// The Party slot's surface form goes in the contract's TEXT filter, on the resolved path and the unresolved path alike (A1309). The reader keeps it for the core's own name match and never
	// forwards it to the target (REQ-CTX-007, AGENT-09).
	if err == nil && t.search.CounterpartySurface != "" {
		if _, has := n.Fields.Key(sourceread.RolePartyName); has {
			err = add(sourceread.RolePartyName, struct {
				Kind string `json:"kind"`
				Text string `json:"text"`
			}{candFilterText, t.search.CounterpartySurface})
		}
	}
	return req, err
}

// candCheckAnswer holds the answer to the contract before any of it is used: for this tenant and this correlation, within the pack's raw bound, and each candidate of the contract's
// shape and of the pack's resource kind, none twice. A candidate that fails is a refusal of the whole answer, never a trimmed list. The reader has already scoped its rows to the
// principal; the response has no member that could prove it again, so the request is where the scope is held (REQ-CTX-006).
func candCheckAnswer(r contracts.CandidatesResponseV3, req contracts.CandidatesRequestV2, n CandidateNode) ([]contracts.CandidatesResponseV3Candidate, error) {
	bad := refuseCandidates(ErrBadAnswer, nil)
	if !candVersionShape.MatchString(string(r.SchemaVersion)) || r.TenantId != req.TenantId || r.CorrelationId != req.CorrelationId || len(r.Candidates) > n.MaxRaw {
		return nil, bad
	}
	seen := make(map[string]bool, len(r.Candidates))
	for _, c := range r.Candidates {
		if seen[c.CandidateId] || !candidateOK(c, n) {
			return nil, bad
		}
		seen[c.CandidateId] = true
	}
	return append([]contracts.CandidatesResponseV3Candidate(nil), r.Candidates...), nil
}

// candidateOK holds one candidate to the contract and to the pack: its id, its reference of the node's kind and its instant here; every attribute and score by the pack's field table, under
// whatever names the pack gave them (A1108; a currency is a code of the one currency table, A1068; a party is an ordinal, never a name, A676); and the pack's closed values.
func candidateOK(c contracts.CandidatesResponseV3Candidate, n CandidateNode) bool {
	id, found := strings.CutPrefix(string(c.ResourceRef), n.ResourceKind+":")
	return candIDShape.MatchString(c.CandidateId) && found && candRefIDShape.MatchString(id) && candInstantShape.MatchString(string(c.OccurredAt)) &&
		n.Fields.Check(c) && candPermitted(c, n.Permitted)
}

// candPermitted checks that every closed field the pack declares is among the candidate's attributes with one of the pack's values. The names and the values are pack data; none is written
// here (INV-14).
func candPermitted(c contracts.CandidatesResponseV3Candidate, permitted map[string][]string) bool {
	for field, values := range permitted {
		value, ok := candidatefields.Text(c, field)
		if !ok || !slices.Contains(values, value) {
			return false
		}
	}
	return len(permitted) > 0
}

// candDigitRun is the longest run of consecutive digits in s. A digit is a number of any script and any kind (Unicode categories Nd, Nl and No: Arabic-Indic, fullwidth, superscript
// and circled digits count), so a number cannot slip past the masking limit by changing script (A555, AGENT-13).
func candDigitRun(s string) int {
	longest, run := 0, 0
	for _, r := range s {
		if unicode.IsNumber(r) {
			run++
			longest = max(longest, run)
		} else {
			run = 0
		}
	}
	return longest
}

// rankAndLabel scores and labels the candidates through the two ports and checks what they answer. No candidate is scored here, no label made, and none defaulted: a score
// that is missing, repeated, for a stranger or outside 0 to 10000, and a label that is empty, too long a digit run, outside the listed attributes or naming the resource, is a
// refusal of the whole answer.
func (c Candidates) rankAndLabel(ctx context.Context, search CandidateSearch, rows []contracts.CandidatesResponseV3Candidate, n CandidateNode) ([]intake.RankedCandidate, error) {
	if len(rows) == 0 {
		return nil, nil
	}
	scores, err := c.ranker.Rank(ctx, search, append([]contracts.CandidatesResponseV3Candidate(nil), rows...))
	if err != nil {
		return nil, refuseCandidates(ErrCandidatesRank, err)
	}
	byID := make(map[string]int64, len(rows))
	for _, s := range scores {
		if _, dup := byID[s.CandidateID]; dup || s.ScoreBP < 0 || s.ScoreBP > candBPUnit {
			return nil, refuseCandidates(ErrBadAnswer, nil)
		}
		byID[s.CandidateID] = s.ScoreBP
	}
	if len(byID) != len(rows) {
		return nil, refuseCandidates(ErrBadAnswer, nil)
	}
	askable := make(map[string]bool, len(n.Disambiguation.AttributeOrder))
	for _, a := range n.Disambiguation.AttributeOrder {
		askable[a.Name] = true
	}
	out := make([]intake.RankedCandidate, 0, len(rows))
	for _, row := range labelRows(rows, n.Fields, func(id string) bool { return byID[id] >= n.Disambiguation.Floor }) {
		score, ok := byID[row.CandidateId]
		if !ok {
			return nil, refuseCandidates(ErrBadAnswer, nil)
		}
		l, err := c.labeller.Label(row)
		if err != nil {
			return nil, refuseCandidates(ErrCandidatesRank, err)
		}
		attrs, ok := candCheckLabel(l, row, n.Disambiguation.MaxDigitRun, askable)
		if !ok {
			return nil, refuseCandidates(ErrBadAnswer, nil)
		}
		out = append(out, intake.RankedCandidate{Candidate: decide.Candidate{ID: row.CandidateId, Display: l.Display, Attrs: attrs}, Score: score})
	}
	return out, nil
}

// labelRows is the rows as they are labelled: without each value a source may leave out that some offered row lacks, so that no option differs from another only because the source said less about it
// (AMB-03, REQ-AMB-004). The rows themselves are not changed.
func labelRows(rows []contracts.CandidatesResponseV3Candidate, fields candidatefields.Table, offered func(id string) bool) []contracts.CandidatesResponseV3Candidate {
	drop := map[string]bool{}
	for _, f := range fields.Fields() {
		for _, row := range rows {
			if _, has := candidatefields.Attribute(row, f.Key); candidatefields.Optional(f.Role) && !has && offered(row.CandidateId) {
				drop[f.Key] = true
			}
		}
	}
	if len(drop) == 0 {
		return rows
	}
	out := slices.Clone(rows)
	for i := range out {
		out[i].Attributes = slices.DeleteFunc(slices.Clone(out[i].Attributes), func(a contracts.CandidatesResponseV3Attribute) bool { return drop[string(a.Key)] })
	}
	return out
}

// candCheckLabel holds a label to what REQ-AMB-004 and AGENT-13 ask of it, and returns its own copy of the attributes.
func candCheckLabel(l CandidateLabel, row contracts.CandidatesResponseV3Candidate, maxRun int, askable map[string]bool) (map[string]string, bool) {
	_, resourceID, _ := strings.Cut(string(row.ResourceRef), ":")
	shows := func(s string) bool {
		return candDigitRun(s) <= maxRun && !strings.Contains(s, resourceID) && !strings.Contains(s, row.CandidateId)
	}
	if strings.TrimSpace(l.Display) == "" || !shows(l.Display) {
		return nil, false
	}
	attrs := make(map[string]string, len(l.Attrs))
	for k, v := range l.Attrs {
		if !askable[k] || !shows(v) {
			return nil, false
		}
		attrs[k] = v
	}
	return attrs, true
}
