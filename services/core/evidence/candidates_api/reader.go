package candidates_api

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// MaxCandidates is the most candidates one answer holds: the maxItems of candidates-response.v3 (REQ-CTX-006). It is the contract's number, not a setting.
const MaxCandidates = 20

const (
	schemaVersion  = "3.0"         // candidates-response.v3 (A905, AGENT-15; A676): the pack's attributes; no name of any kind leaves the read
	requestMajor   = "2."          // candidates-request.v2: filters keyed by the pack's fields
	openMajor      = "3."          // candidates-request.v3: the same search with no time window (A1184)
	maxSurfaceRune = 64            // maxLength of counterparty_surface in the contract
	maxMatchPart   = 1_000_000_000 // the contract's bound on a share's numerator and denominator
	// maxMinorAmount is the maximum of money.v2 MinorAmount (2^53-1), the bound candidates-response.v3 holds. The generated Go integer type carries no bound, so the bound lives here and a test reads it from
	// contracts/schemas/money.v2.json and fails if the two differ (A689).
	maxMinorAmount = 9007199254740991
	idHexLen       = 16 // hex characters of the candidate id taken from the digest
)

var (
	tenantRe        = regexp.MustCompile(`^ten_[0-9A-Za-z]{2,32}$`)
	principalRe     = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	correlRe        = regexp.MustCompile(`^corr_[0-9A-Za-z]{2,32}$`)
	kindRe          = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	refTailRe       = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	timestampRe     = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
	lastFourExactRe = regexp.MustCompile(`^[0-9]{4}$`)
	errorNoValue    = "candidates_api: "
)

// The refusals. Their text is fixed and carries no row, no reference, no identifier and no word of the cause (AGENT-13); the cause stays reachable with errors.Is.
var (
	ErrConfig     = errors.New(errorNoValue + "the reader is not configured")
	ErrRequest    = errors.New(errorNoValue + "the request is not one this reader answers")
	ErrRead       = errors.New(errorNoValue + "the candidate search failed")
	ErrTooMany    = errors.New(errorNoValue + "the search found more than the contract allows")
	ErrIncomplete = errors.New(errorNoValue + "the search did not mark its answer complete")
	ErrMalformed  = errors.New(errorNoValue + "a row of the answer cannot be made safe")
)

type refusal struct {
	kind  error
	cause error
}

func (e *refusal) Error() string        { return e.kind.Error() }
func (e *refusal) Is(target error) bool { return target == e.kind }
func (e *refusal) Unwrap() error        { return e.cause }

func refuse(kind, cause error) error { return &refusal{kind: kind, cause: cause} }

// Match is how well a counterparty's name matched what the user said, as an exact share in [0, 1] (A676). It is exact so that ranking does not change by rounding: the same fractions the
// reference matcher gives, and nothing of the name.
type Match struct{ Numerator, Denominator int64 }

// RecipientMatcher is the recipient match, computed in core (A676): it is given what the user said (the request's counterparty_surface) and a counterparty's name, and returns only the match.
// The name goes in and never comes out: an error from it is dropped for a fixed refusal. The production matcher is the pack's recipient matcher; it is not this package's.
type RecipientMatcher interface {
	Match(surface, name string) (Match, error)
}

// PartyHistory says whether the principal has dealt with a party before. Like the matcher, it is given the name and returns nothing of it (A676). How far back "before" reaches is the
// implementation's configuration; this package holds no window.
type PartyHistory interface {
	Known(ctx context.Context, scope sourceread.Scope, name string) (bool, error)
}

// Config is everything the reader needs; nothing has a default (AGENT-16). Parties may be nil: the field of the party-known role is then left out and scores nothing.
type Config struct {
	Parties      PartyHistory
	Source       sourceread.Searcher // the role-keyed, principal-scoped candidate search (A1108; PCK-07 B3): a connector implements it, and the core names none
	SourceID     string              // the pack's id of the evidence source the search reads (an opaque setting: the core names no source, A1250)
	Matcher      RecipientMatcher    // the recipient match, computed in core from the request's counterparty_surface
	ReadTimeout  time.Duration       // the deadline of the search; from configuration, zero refuses
	ResourceKind string              // the pack's <vertical>.<kind> of the resource this reader serves
	// Unbounded is set only when the pack marks the resource kind `time_bounded: false` (A1184); the reader then answers ReadUnbounded. The zero value is time-bounded.
	Unbounded bool
	// Fields is the pack's candidate table: which field each value the source returns fills, by its role (A1108). This reader holds no field's name.
	Fields candidatefields.Table
}

// Reader is the principal-scoped candidates read (REQ-CTX-006). It reads as the request's tenant and principal, which the caller took from the authenticated session,
// never from the model (INV-12). It decides nothing and calls no model (INV-01): it returns the candidate-shaped rows, newest first, with no name of any kind (A676).
type Reader struct {
	cfg Config
	ok  bool
}

// New refuses a configuration with a missing part.
func New(cfg Config) (Reader, error) {
	switch {
	case cfg.Source == nil, cfg.SourceID == "", cfg.Matcher == nil, cfg.ReadTimeout <= 0, !kindRe.MatchString(cfg.ResourceKind), len(cfg.Fields.Fields()) == 0:
		return Reader{}, refuse(ErrConfig, nil)
	}
	return Reader{cfg: cfg, ok: true}, nil
}

// Read answers one candidates request, or refuses it. An error is never an empty list, and the answer is never cut: more rows than the contract allows, or a page the
// source did not mark complete, is refused whole.
func (r Reader) Read(ctx context.Context, req contracts.CandidatesRequestV2) (contracts.CandidatesResponseV3, error) {
	none := contracts.CandidatesResponseV3{}
	if !r.ok {
		return none, refuse(ErrConfig, nil)
	}
	if !strings.HasPrefix(req.SchemaVersion, requestMajor) {
		return none, refuse(ErrRequest, nil)
	}
	return r.answer(ctx, req, false)
}

// ReadUnbounded is Read for a resource kind that is not time-bounded (A1184, A1187(3)): the search has no window, is the request's tenant and principal only, and a result that reaches
// MaxCandidates is incomplete, since more may lie past it. A reader of a time-bounded kind refuses it.
func (r Reader) ReadUnbounded(ctx context.Context, req contracts.CandidatesRequestV3) (contracts.CandidatesResponseV3, error) {
	none := contracts.CandidatesResponseV3{}
	if !r.ok {
		return none, refuse(ErrConfig, nil)
	}
	if !r.cfg.Unbounded || !strings.HasPrefix(req.SchemaVersion, openMajor) {
		return none, refuse(ErrRequest, nil)
	}
	filters := make(map[string]contracts.CandidatesRequestV2Filter, len(req.Filters))
	for key, f := range req.Filters {
		filters[key] = contracts.CandidatesRequestV2Filter(f)
	}
	return r.answer(ctx, contracts.CandidatesRequestV2{SchemaVersion: req.SchemaVersion, TenantId: req.TenantId, CorrelationId: req.CorrelationId, PrincipalRef: req.PrincipalRef,
		ResourceKind: req.ResourceKind, Filters: filters}, true)
}

// answer runs one checked search and shapes its rows. open is a search with no window.
func (r Reader) answer(ctx context.Context, req contracts.CandidatesRequestV2, open bool) (contracts.CandidatesResponseV3, error) {
	none := contracts.CandidatesResponseV3{}
	s, scope, err := r.query(req, open)
	if err != nil {
		return none, err
	}
	answer := func(c []contracts.CandidatesResponseV3Candidate) contracts.CandidatesResponseV3 {
		return contracts.CandidatesResponseV3{SchemaVersion: schemaVersion, TenantId: req.TenantId, CorrelationId: req.CorrelationId, Candidates: c}
	}
	if s.nothing {
		// A689: a candidate's quantity is above zero, so a range of 0 to 0 can match none: the answer is empty and complete, and the source is not called.
		return answer([]contracts.CandidatesResponseV3Candidate{}), nil
	}
	cctx, cancel := context.WithTimeout(ctx, r.cfg.ReadTimeout)
	defer cancel()
	ask := sourceread.SearchRequest{Target: sourceread.Target{Source: r.cfg.SourceID, ResourceKind: r.cfg.ResourceKind}, Bounds: s.bounds, Limit: MaxCandidates + 1}
	found, err := r.cfg.Source.Search(cctx, scope, ask)
	if err != nil {
		// A target that answered with bytes it cannot read is an answer that cannot be made safe, not a search that could not be made.
		if pe := sourceread.ErrorOf(err); pe != nil && pe.Failure == sourceread.FailureMalformed {
			return none, refuse(ErrMalformed, err)
		}
		return none, refuse(ErrRead, err)
	}
	if len(found.Records) > MaxCandidates {
		return none, refuse(ErrTooMany, nil)
	}
	if !found.Complete || found.NextCursor != "" || (open && len(found.Records) == MaxCandidates) {
		return none, refuse(ErrIncomplete, nil)
	}
	if err := sourceread.CheckSearch(ask, found); err != nil {
		return none, refuse(ErrMalformed, err)
	}
	out, err := r.shape(req, s, found.Records)
	if err != nil {
		return none, err
	}
	if err := r.parties(cctx, scope, req, found.Records, out); err != nil {
		return none, err
	}
	return answer(out), nil
}

// parties adds, to each candidate, whether the principal has dealt with its party before, when the pack has a field of that role and there is a source for it. It runs under the read's
// deadline. A source that fails refuses the whole answer, never a "no": its own error is dropped, because it may hold the name.
func (r Reader) parties(ctx context.Context, scope sourceread.Scope, req contracts.CandidatesRequestV2, rows []sourceread.Record, out []contracts.CandidatesResponseV3Candidate) error {
	key, ok := r.cfg.Fields.Key(sourceread.RolePartyKnown)
	if !ok || r.cfg.Parties == nil {
		return nil
	}
	names := make(map[string]string, len(rows))
	for _, c := range rows {
		names[candidateID(string(req.TenantId), string(req.PrincipalRef), refTail(c.Ref))] = c.Values[sourceread.RolePartyName]
	}
	for i := range out {
		known, err := r.cfg.Parties.Known(ctx, scope, names[out[i].CandidateId])
		if err != nil {
			return refuse(ErrRead, nil)
		}
		out[i].Attributes = append(out[i].Attributes, contracts.CandidatesResponseV3Attribute{Key: contracts.CandidatesResponseV3Key(key),
			ValueType: contracts.CandidatesResponseV3AttributeValueTypeBOOLEAN, Value: contracts.CandidatesResponseV3AttributeValue(strconv.FormatBool(known))})
		if !r.cfg.Fields.Check(out[i]) {
			return refuse(ErrMalformed, nil)
		}
	}
	return nil
}

// search is a request turned into what the source is asked and what the rows are then held to.
type search struct {
	bounds  []sourceread.Bound // what the source is asked, by role
	surface *string            // the words said about the other party, for the name match
	equals  map[string]string  // field key to the value a row must have
	nothing bool               // the quantity range matches no row
}

// query checks the request and builds the search. Every filter is on a field of the pack's table, of the kind the table gives it, and its role says what it filters; one this reader cannot
// apply is a refusal, never ignored. No window, no read (REQ-AMB-002), unless the search is open: then a window is not taken at all (A1184).
func (r Reader) query(req contracts.CandidatesRequestV2, open bool) (search, sourceread.Scope, error) {
	bad := func() (search, sourceread.Scope, error) { return search{}, sourceread.Scope{}, refuse(ErrRequest, nil) }
	if !tenantRe.MatchString(string(req.TenantId)) || !principalRe.MatchString(string(req.PrincipalRef)) ||
		!correlRe.MatchString(string(req.CorrelationId)) || req.ResourceKind != r.cfg.ResourceKind {
		return bad()
	}
	s := search{equals: map[string]string{}}
	windowed := false
	for key, raw := range req.Filters {
		f, ok := r.cfg.Fields.Field(key)
		var head struct {
			Kind string `json:"kind"`
		}
		if !ok || json.Unmarshal(raw, &head) != nil || head.Kind != f.Filter {
			return bad()
		}
		switch {
		case f.Role == sourceread.RoleOccurredAt && head.Kind == "WINDOW" && !open:
			var w contracts.CandidatesRequestV2WindowFilter
			if json.Unmarshal(raw, &w) != nil || !window(string(w.From), string(w.To)) {
				return bad()
			}
			s.bounds, windowed = append(s.bounds, sourceread.Bound{Role: sourceread.RoleOccurredAt, Min: string(w.From), Max: string(w.To)}), true
		case f.Role == sourceread.RoleQuantityMinor && head.Kind == "RANGE":
			var q contracts.CandidatesRequestV2RangeFilter
			if json.Unmarshal(raw, &q) != nil || q.Unit == nil {
				return bad()
			}
			lo, hi := int64(q.Min), int64(q.Max)
			// A689 round 2: both bounds are held to the contract's maximum (the generated type is an int64 with none) and the unit to the pack's units, before the source is asked.
			if lo < 0 || hi < 0 || lo > hi || lo > maxMinorAmount || hi > maxMinorAmount || !r.unitOK(string(*q.Unit)) {
				return bad()
			}
			s.bounds, s.nothing = append(s.bounds, sourceread.Bound{Role: sourceread.RoleQuantityMinor, Min: strconv.FormatInt(lo, 10), Max: strconv.FormatInt(hi, 10)}), hi == 0
		case f.Role == sourceread.RolePartyName && head.Kind == "TEXT":
			var text contracts.CandidatesRequestV2TextFilter
			if json.Unmarshal(raw, &text) != nil {
				return bad()
			}
			if n := utf8.RuneCountInString(text.Text); n < 1 || n > maxSurfaceRune {
				return bad()
			}
			s.surface = &text.Text // for the core's own name match only: the words never go into the adapter query sent to the target (A1309, REQ-CTX-007, AGENT-09)
		case (f.Role == sourceread.RoleUnit || f.Role == sourceread.RoleDirection) && head.Kind == "EQUALS":
			var eq contracts.CandidatesRequestV2EqualsFilter
			// A value outside the pack's closed set for the field is a bad request, not a complete answer with no candidate in it.
			if json.Unmarshal(raw, &eq) != nil || (len(f.Values) > 0 && !slices.Contains(f.Values, eq.Value)) {
				return bad()
			}
			s.equals[key] = eq.Value
		default:
			return bad()
		}
	}
	probe := sourceread.SearchRequest{Target: sourceread.Target{Source: r.cfg.SourceID, ResourceKind: r.cfg.ResourceKind}, Bounds: s.bounds, Limit: MaxCandidates + 1}
	if !(windowed || open) || probe.Validate() != nil {
		return bad()
	}
	return s, sourceread.Scope{TenantID: string(req.TenantId), PrincipalID: string(req.PrincipalRef)}, nil
}

// window reports two UTC instants of the contract's shape, the first not after the second.
func window(from, to string) bool {
	if !timestampRe.MatchString(from) || !timestampRe.MatchString(to) {
		return false
	}
	f, errF := time.Parse(time.RFC3339Nano, from)
	t, errT := time.Parse(time.RFC3339Nano, to)
	return errF == nil && errT == nil && !f.After(t)
}

// shape turns the rows into candidates, newest first, ties on the candidate id, and numbers the counterparties in that order. A name is used for two things inside this function and for nothing
// else: the name match, which is computed here, and the equality of two names after normalisation, which decides with the source's suffix whether two candidates share an ordinal (partyNumbers). Neither
// puts any of it in the answer.
func (r Reader) shape(req contracts.CandidatesRequestV2, s search, rows []sourceread.Record) ([]contracts.CandidatesResponseV3Candidate, error) {
	out := make([]contracts.CandidatesResponseV3Candidate, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	times := make(map[string]time.Time, len(rows))
	parties := make(map[string]party, len(rows))
	for _, c := range rows {
		cand, at, err := r.candidate(req, s.surface, c)
		if err != nil || seen[c.Ref] {
			return nil, refuse(ErrMalformed, nil)
		}
		seen[c.Ref] = true
		if !matches(cand, s.equals) {
			continue
		}
		times[cand.CandidateId] = at
		parties[cand.CandidateId] = party{name: normalName(c.Values[sourceread.RolePartyName]), suffix: c.Values[sourceread.RolePartySuffix]}
		out = append(out, cand)
	}
	sort.Slice(out, func(i, j int) bool {
		ti, tj := times[out[i].CandidateId], times[out[j].CandidateId]
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].CandidateId < out[j].CandidateId
	})
	key, numbered := r.cfg.Fields.Key(sourceread.RolePartyOrdinal)
	ordinals := newPartyNumbers()
	for i := range out {
		if numbered {
			out[i].Attributes = append(out[i].Attributes, textAttribute(key, strconv.Itoa(ordinals.of(parties[out[i].CandidateId]))))
		}
		if !r.cfg.Fields.Check(out[i]) {
			return nil, refuse(ErrMalformed, nil)
		}
	}
	return out, nil
}

// matches reports that a candidate has every value the equality filters ask for.
func matches(c contracts.CandidatesResponseV3Candidate, equals map[string]string) bool {
	for key, want := range equals {
		if got, ok := candidatefields.Text(c, key); !ok || got != want {
			return false
		}
	}
	return true
}

func textAttribute(key, value string) contracts.CandidatesResponseV3Attribute {
	raw, _ := json.Marshal(value) // a string always marshals
	return contracts.CandidatesResponseV3Attribute{Key: contracts.CandidatesResponseV3Key(key), ValueType: contracts.CandidatesResponseV3AttributeValueTypeSTRING, Value: raw}
}

// normalName is what makes two spellings one counterparty: lower case, white space collapsed to single spaces, trimmed. It is for equality only and is never returned.
func normalName(s string) string { return strings.Join(strings.Fields(strings.ToLower(s)), " ") }

// candidate fills the pack's fields from one record, each by its role. The ordinal is added by the caller, which knows the order. The quantity, its unit, the time and the other party's name are
// what this reader itself uses, so a record without one is refused; a field of any other role the record gives no value for is left out, and the pack's table then decides whether the candidate
// can stand (Fields.Check).
func (r Reader) candidate(req contracts.CandidatesRequestV2, surface *string, rec sourceread.Record) (contracts.CandidatesResponseV3Candidate, time.Time, error) {
	var zero contracts.CandidatesResponseV3Candidate
	id := refTail(rec.Ref)
	v := rec.Values
	amount, err := strconv.ParseInt(v[sourceread.RoleQuantityMinor], 10, 64)
	unit, occurred, name := v[sourceread.RoleUnit], v[sourceread.RoleOccurredAt], v[sourceread.RolePartyName]
	if err != nil || amount < 1 || !refTailRe.MatchString(id) || !r.moneyOK(amount, unit) {
		return zero, time.Time{}, ErrMalformed
	}
	at, err := time.Parse(time.RFC3339Nano, occurred)
	if err != nil || !timestampRe.MatchString(occurred) || normalName(name) == "" {
		return zero, time.Time{}, ErrMalformed
	}
	attrs := []contracts.CandidatesResponseV3Attribute{}
	for _, f := range r.cfg.Fields.Fields() {
		switch f.Role {
		case sourceread.RoleQuantityMinor:
			u := contracts.CandidatesResponseV3AttributeUnit(unit)
			attrs = append(attrs, contracts.CandidatesResponseV3Attribute{Key: contracts.CandidatesResponseV3Key(f.Key), ValueType: contracts.CandidatesResponseV3AttributeValueTypeINTEGER,
				Value: contracts.CandidatesResponseV3AttributeValue(strconv.FormatInt(amount, 10)), Unit: &u})
		case sourceread.RoleUnit:
			attrs = append(attrs, textAttribute(f.Key, unit))
		case sourceread.RoleDirection:
			if d, ok := v[sourceread.RoleDirection]; ok {
				attrs = append(attrs, textAttribute(f.Key, d))
			}
		case sourceread.RoleContainerSuffix:
			if !lastFourExactRe.MatchString(v[sourceread.RoleContainerSuffix]) {
				return zero, time.Time{}, ErrMalformed
			}
			attrs = append(attrs, textAttribute(f.Key, v[sourceread.RoleContainerSuffix]))
		case sourceread.RolePartySuffix:
			if s, ok := v[sourceread.RolePartySuffix]; ok { // left out when the source does not say (AMB-03)
				if !lastFourExactRe.MatchString(s) {
					return zero, time.Time{}, ErrMalformed
				}
				attrs = append(attrs, textAttribute(f.Key, s))
			}
		}
	}
	scores := map[string]contracts.CandidatesResponseV3Share{}
	for _, sid := range r.cfg.Fields.Matched() {
		match, err := r.match(surface, name)
		if err != nil {
			return zero, time.Time{}, ErrMalformed
		}
		scores[sid] = contracts.CandidatesResponseV3Share{Numerator: match.Numerator, Denominator: match.Denominator}
	}
	return contracts.CandidatesResponseV3Candidate{
		CandidateId: candidateID(string(req.TenantId), string(req.PrincipalRef), id),
		ResourceRef: contracts.CommonV1ResourceRef(r.cfg.ResourceKind + ":" + id),
		OccurredAt:  contracts.CommonV1Timestamp(occurred),
		Attributes:  attrs, FeatureScores: &scores,
	}, at, nil
}

// refTail is the id of a record reference `<kind>:<id>` (A1313): the part after the first colon.
func refTail(ref string) string {
	_, id, _ := strings.Cut(ref, ":")
	return id
}

// match is the name match: 0/1 when the request carries no name text (nothing to match, nothing asked), else the matcher's, which must be an exact share in [0, 1]. A matcher that
// fails or answers outside that is a refusal of the whole answer with fixed text, and the matcher's own text is dropped (it may hold the name).
func (r Reader) match(surface *string, name string) (Match, error) {
	if surface == nil {
		return Match{Numerator: 0, Denominator: 1}, nil
	}
	m, err := r.cfg.Matcher.Match(*surface, name)
	if err != nil || m.Denominator < 1 || m.Denominator > maxMatchPart || m.Numerator < 0 || m.Numerator > m.Denominator {
		return Match{}, ErrMalformed
	}
	return m, nil
}

// candidateID is derived from the tenant, the principal and the reference, so it is stable, and it is not the reference.
func candidateID(tenant, principal, ref string) string {
	sum := sha256.Sum256([]byte(tenant + "\x00" + principal + "\x00" + ref))
	// Letters only: the id is recorded in CANDIDATES_RESOLVED, and a payload string with a run of more than four digits is refused by the Record, which a hex digest has by chance (A1312).
	out := []byte(hex.EncodeToString(sum[:])[:idHexLen])
	for i, c := range out {
		if c >= '0' && c <= '9' {
			out[i] = 'g' + (c - '0') // 0..9 become g..p; a..f stay: 16 letters in all
		}
	}
	return "cand_" + string(out)
}

// unitOK is true when the code is one of the units the loaded pack declares in `units[]` (A905). The core holds no unit of its own, so which units exist is the pack's to say.
func (r Reader) unitOK(code string) bool { return r.cfg.Fields.HasUnit(code) }

// moneyOK checks a candidate's amount and unit (A689): the unit is one of the pack's, the amount a whole minor amount within the bound of money.v2 (candidates-response.v3). Nothing about the row is in a refusal.
func (r Reader) moneyOK(amount int64, unit string) bool {
	return amount >= 0 && amount <= maxMinorAmount && r.unitOK(unit)
}
