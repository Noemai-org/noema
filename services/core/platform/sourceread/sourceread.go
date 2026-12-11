// Package sourceread is the generic read port of the Evidence Layer (EVD-07, A5; REQ-CTX-001, REQ-ENV-001; INV-12, INV-14, INV-19, AGENT-04): evidence reads source records by subject
// reference through one SourceReader, whatever the target system's topology is. Which sources there are, and which pack-declared source answers which target, is data the composition gives
// the connector layer; evidence code holds no ledger, switch, destination or case and imports no connector package (SoT §51).
//
// May import: the standard library. It is imported by the evidence packages and by the connector layer (adapters), which implements SourceReader.
//
// Must never: import a connector, a power (trust, execution, outcome, record) or a model, name a vertical, or read the clock.
package sourceread

import (
	"context"
	"regexp"
	"time"
)

// Provenance is what the Evidence Layer needs next to a decoded answer: the SHA-256 of the exact bytes the adapter received (layer.Observation.RawHash), and the label the source put on
// its data, passed through so the Record shows it (AGENT-25).
type Provenance struct {
	RawHash    string // "sha256:" and 64 lower-case hex digits
	DataSource string
	Synthetic  bool
}

var rawHashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Validate refuses a provenance that cannot back an evidence item: no wire hash, or data that is not labelled synthetic.
func (p Provenance) Validate() error {
	if !rawHashPattern.MatchString(p.RawHash) {
		return Malformed("provenance.raw_hash")
	}
	if p.DataSource == "" || !p.Synthetic {
		return Malformed("provenance.label")
	}
	return nil
}

// Scope says whose data a read may reach. PrincipalID comes from the authenticated session only, never from model output or user text (INV-12, AGENT-10).
type Scope struct {
	TenantID    string
	PrincipalID string
}

// Validate refuses a scope that would reach nothing in particular.
func (s Scope) Validate() error {
	if s.TenantID == "" || s.PrincipalID == "" {
		return &ReadError{Failure: ReadInvalid, RawCode: "SOURCE:SCOPE_INCOMPLETE"}
	}
	return nil
}

// ReadFailure is why a read produced no usable answer. UNKNOWN and UNAVAILABLE are real answers (PERD 34.4): the caller maps them to an evidence status and never to "does not exist".
type ReadFailure string

// Every read failure.
const (
	ReadUnavailable  ReadFailure = "UNAVAILABLE"  // timeout, reset, 5xx, 429, no response
	ReadNotFound     ReadFailure = "NOT_FOUND"    // 404: the id is not in this tenant's scope
	ReadInvalid      ReadFailure = "INVALID"      // 400: the adapter or its caller built a bad query
	ReadUnauthorized ReadFailure = "UNAUTHORIZED" // 401 or 403: the adapter's credential or scope is wrong
	ReadMalformed    ReadFailure = "MALFORMED"    // a 2xx body the adapter cannot read: schema drift is UNKNOWN
)

// ReadError is returned by the read methods. It carries no response body and no credential.
type ReadError struct {
	Failure    ReadFailure
	RawCode    string
	RetryAfter time.Duration
	// RawHash is "sha256:" and the hex SHA-256 of the response bytes the adapter received, set wherever it has them (a non-2xx body, a malformed 2xx body). It is empty only when no
	// bytes arrived (a timeout, a reset, no response). The Evidence Layer needs it to hash an error read.
	RawHash string
}

func (e *ReadError) Error() string {
	return "case read failed: " + string(e.Failure) + " (" + e.RawCode + ")"
}

// Malformed is the error of an answer whose field the port cannot use.
func Malformed(what string) error {
	return &ReadError{Failure: ReadMalformed, RawCode: "SOURCE:" + what}
}

// Invalid is the error of a query the source would have to guess about.
func Invalid(what string) error { return &ReadError{Failure: ReadInvalid, RawCode: "SOURCE:" + what} }

// Target names what is read: the pack-declared evidence source and the resource kind of the thing read. Two targets may share a source id; the resource kind tells them apart.
type Target struct {
	Source       string
	ResourceKind string
}

// Answer is what one read of one target about one subject came to. The connector layer normalises the source's own shapes into it; the Evidence Layer never sees them.
//
// Unavailable means the source could not say (a server-side failure): nothing else of the answer is to be used. Malformed means an answer arrived that cannot be used (a field that does
// not parse, a record of another subject, a marker that disagrees with its cursor): the Provenance then still names the bytes. Otherwise the answer is usable: Payload for a single record
// read (EffectiveAt, Determinate as the source's own state says), Rows and Complete for a list read, with Keys the identifiers of its records and Empty true only for a list that is complete and
// holds none.
type Answer struct {
	Unavailable bool
	Malformed   bool
	Provenance  Provenance
	EffectiveAt time.Time // zero: no record carried a time; the caller uses its clock
	Determinate bool
	Payload     map[string]any
	Rows        []any
	Complete    bool
	Keys        []string
	Empty       bool
}

// SourceReader reads one target about one subject in the session's scope. Every read is scoped to one authenticated principal; there is no global search. A transport failure is a
// *ReadError, never an empty answer.
type SourceReader interface {
	Read(ctx context.Context, scope Scope, target Target, subjectRef string) (Answer, error)
}

// Candidate is one record a principal may be asking about, as a search returned it.
type Candidate struct {
	Ref          string
	AccountRef   string
	Direction    string
	AmountMinor  int64
	Currency     string
	Counterparty string
	OccurredAt   string // RFC 3339
}

// CandidateQuery is a scoped, bounded candidate search: by account, time window, amount range and counterparty. An unset bound or filter is no filter; Limit is required.
type CandidateQuery struct {
	AccountRef     string
	From           string
	To             string
	AmountMinMinor int64
	AmountMaxMinor int64
	Counterparty   string
	Limit          int
	Cursor         string
}

// CandidatePage is one page of candidates. Complete is the explicit completeness marker.
type CandidatePage struct {
	Items      []Candidate
	Complete   bool
	NextCursor string
	Provenance Provenance
}

// ProvesAbsence is true only for an empty page that the source marked complete. An empty incomplete page proves nothing (PERD 34.4, EC-S11).
func (p CandidatePage) ProvesAbsence() bool { return len(p.Items) == 0 && p.Complete }

// CandidateSearcher is the candidate search of a source.
type CandidateSearcher interface {
	FindCandidates(ctx context.Context, scope Scope, q CandidateQuery) (CandidatePage, error)
}

// MaxCandidatePage is the largest page a candidate search may ask for.
const MaxCandidatePage = 100

// Direction of a candidate transaction.
const (
	DirectionOutgoing = "OUTGOING"
	DirectionIncoming = "INCOMING"
)

// Validate refuses a candidate with a missing field, a direction that is neither OUTGOING nor INCOMING, a non-positive amount or a time that is not RFC 3339: a malformed candidate is
// MALFORMED, never an ordinary one.
func (c Candidate) Validate() error {
	if c.Direction != DirectionOutgoing && c.Direction != DirectionIncoming {
		return Malformed("candidate.direction")
	}
	for field, v := range map[string]string{"transaction_ref": c.Ref, "account_ref": c.AccountRef, "currency": c.Currency} {
		if v == "" {
			return Malformed("candidate." + field)
		}
	}
	if c.AmountMinor <= 0 {
		return Malformed("candidate.amount_minor")
	}
	if _, err := time.Parse(time.RFC3339, c.OccurredAt); err != nil {
		return Malformed("candidate.occurred_at")
	}
	return nil
}

// Validate refuses a query the source would have to guess about.
func (q CandidateQuery) Validate() error {
	if q.Limit <= 0 || q.Limit > MaxCandidatePage {
		return Invalid("TRANSACTIONS:LIMIT")
	}
	if q.AmountMinMinor < 0 || q.AmountMaxMinor < 0 || (q.AmountMaxMinor > 0 && q.AmountMinMinor > q.AmountMaxMinor) {
		return Invalid("TRANSACTIONS:AMOUNT_RANGE")
	}
	var from, to time.Time
	var err error
	if q.From != "" {
		if from, err = time.Parse(time.RFC3339, q.From); err != nil {
			return Invalid("TRANSACTIONS:FROM")
		}
	}
	if q.To != "" {
		if to, err = time.Parse(time.RFC3339, q.To); err != nil {
			return Invalid("TRANSACTIONS:TO")
		}
	}
	if q.From != "" && q.To != "" && from.After(to) {
		return Invalid("TRANSACTIONS:WINDOW")
	}
	return nil
}
