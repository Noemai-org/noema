package factsource

// The movement facts of the explainer come from the candidate item (EXP-05; ruling A556 under A665, interim, relayed; A711 drops the recipient kind): the candidate
// (candidates-response.v3) holds the three values the movement kinds show: the amount, the account's last four digits and the time. No name of any kind leaves the candidates read
// (A676), so this file reads, copies, masks and emits none and makes no recipient kind. It is the source of that one item and the mapping to the masking core (MovementFacts); it adds
// no masking rule of its own. It reads through a consumer-side port, never the Record or a store, and holds no clock, no float and no word of the pack's vocabulary (INV-14, INV-21).

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/candidatefields"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// The typed errors of the movement source. Their texts name no tenant, reference or value (AGENT-13).
var (
	ErrNoReader       = errors.New("factsource: no candidate reader")
	ErrBadRequest     = errors.New("factsource: the tenant and the resolved resource are both required")
	ErrRead           = errors.New("factsource: the candidate item could not be read")
	ErrTenantMismatch = errors.New("factsource: the candidate item is not the caller's tenant's")
	ErrWrongResource  = errors.New("factsource: the candidate item is not the resolved resource's")
)

// CandidateItem is the one candidate record of the resolved transaction, as the candidates read returned it (candidates-response.v3: no name), with the evidence item's status, the time it was
// read and its source label.
type CandidateItem struct {
	TenantID    string
	Candidate   contracts.CandidatesResponseV3Candidate
	Status      contracts.EnumsV1FactStatus
	ReadAt      time.Time
	SourceLabel string
}

// CandidateReader yields the candidate item of the resolved transaction for the caller's tenant; found is false when there is none. It is the consumer-side port: the adapter that
// implements it (over the candidates read and the sealed snapshot) is wired by the composition.
type CandidateReader interface {
	Resolved(ctx context.Context, tenantID string, ref contracts.CommonV1ResourceRef) (item CandidateItem, found bool, err error)
}

// MovementSource builds the movement kinds from the candidate item.
type MovementSource struct {
	cfg    Config
	fields candidatefields.Table
	r      CandidateReader
}

// NewMovementSource refuses a nil reader, and a Config that is not complete or a field table with no field (ErrConfig); both are the pack's and the deployment's data (no default).
func NewMovementSource(cfg Config, fields candidatefields.Table, r CandidateReader) (*MovementSource, error) {
	if r == nil {
		return nil, ErrNoReader
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if len(fields.Fields()) == 0 {
		return nil, ErrConfig
	}
	return &MovementSource{cfg: cfg, fields: fields, r: r}, nil
}

// readError carries the cause for errors.Is and errors.As while its text stays fixed: the cause may name a value.
type readError struct{ cause error }

func (e *readError) Error() string   { return ErrRead.Error() }
func (e *readError) Unwrap() []error { return []error{ErrRead, e.cause} }

// MovementFacts makes the amount, suffix and time facts of the resolved transaction. No item is three unknowns and no fact (only KNOWN fills a slot, A155; an AMBIGUOUS item is
// not KNOWN). An item of another tenant or another resource (an empty tenant or resource included), a reader error and a bad request are typed errors with no fact.
func (s *MovementSource) MovementFacts(ctx context.Context, tenantID string, ref contracts.CommonV1ResourceRef) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem, error) {
	if tenantID == "" || ref == "" {
		return nil, nil, ErrBadRequest
	}
	item, found, err := s.r.Resolved(ctx, tenantID, ref)
	if err != nil {
		return nil, nil, &readError{cause: err}
	}
	if !found {
		b := newBuilder(time.Time{}, "", contracts.EnumsV1FactStatusUNAVAILABLE)
		for _, k := range s.cfg.Kinds.Subject() {
			b.unknown(k, "SOURCE_NOT_KNOWN")
		}
		return b.facts, b.unkn, nil
	}
	if item.TenantID != tenantID {
		return nil, nil, ErrTenantMismatch
	}
	if item.Candidate.ResourceRef != ref {
		return nil, nil, ErrWrongResource
	}
	facts, unknowns := MovementFacts(s.cfg, movementOf(s.fields, item), item.ReadAt, item.SourceLabel)
	return facts, unknowns, nil
}

// CaseFacts is the three case kinds as unknowns (A556): nothing here reads a case receipt, a plan or an SLA event, so nothing is invented.
func (s *MovementSource) CaseFacts(asOf time.Time, label string) ([]contracts.ExplanationFactsV3FactsItem, []contracts.ExplanationFactsV3UnknownsItem) {
	return Case(s.cfg, CaseRow{Status: contracts.EnumsV1FactStatusUNAVAILABLE}, asOf, label)
}

// movementOf maps the candidate to the masking core's row, carrying only what the three kinds show, each found by the role the pack gives its field (A1108). The account is the
// suffix field's value and only when it is exactly four ASCII digits; a time that is not RFC 3339 with an offset is the zero time (an unknown); the amount and its unit go through as
// given, and the core refuses what it cannot show. An amount the candidate does not give is below zero, which the core refuses too. No other field is carried.
func movementOf(fields candidatefields.Table, it CandidateItem) Movement {
	c := it.Candidate
	p := Movement{AmountMinor: -1, Status: it.Status}
	if key, ok := fields.Key(sourceread.RoleQuantityMinor); ok {
		if minor, unit, ok := candidatefields.Number(c, key); ok {
			p.AmountMinor, p.Currency = minor, unit
		}
	}
	if key, ok := fields.Key(sourceread.RoleContainerSuffix); ok {
		if s, ok := candidatefields.Text(c, key); ok && last4(s) {
			p.AccountRef = s
		}
	}
	if t, err := time.Parse(time.RFC3339, string(c.OccurredAt)); err == nil {
		p.OccurredAt = t.UTC()
	}
	return p
}

func last4(s string) bool {
	if len(s) != 4 {
		return false
	}
	for i := 0; i < 4; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
