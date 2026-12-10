// Package ports holds the generic ports of the core (A1052; INV-14, REQ-NFR-006): the vocabulary a read or a write across the connector boundary is made of, the three ports
// (ActionConnector, TargetRecordReader, SourceReader) and the four neutral archetypes (A1071). It names no industry, no country and no pack id. The connectors under `adapters/<target>/`
// implement the ports; Execution and Evidence depend on this package and never on a connector.
//
// May import: the standard library only. Must never: import a connector, a power (trust, execution, outcome, record) or the contracts.
package ports

import (
	"context"
	"regexp"
	"time"
)

// Scope says whose data a read may reach. PrincipalID comes from the authenticated session only, never from model output or user text (INV-12, AGENT-10).
type Scope struct {
	TenantID    string
	PrincipalID string
}

// Validate refuses a scope that would reach nothing in particular.
func (s Scope) Validate() error {
	if s.TenantID == "" || s.PrincipalID == "" {
		return &ReadError{Failure: ReadInvalid, RawCode: "FIN:SCOPE_INCOMPLETE"}
	}
	return nil
}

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
		return &ReadError{Failure: ReadMalformed, RawCode: "FIN:provenance.raw_hash"}
	}
	if p.DataSource == "" || !p.Synthetic {
		return &ReadError{Failure: ReadMalformed, RawCode: "FIN:provenance.label"}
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
	// RawHash is "sha256:" and the hex SHA-256 of the response bytes the adapter received, set wherever it has them (a non-2xx body, a malformed 2xx body). It is empty only when no bytes
	// arrived (a timeout, a reset, no response). The Evidence Layer needs it to hash an error read.
	RawHash string
}

func (e *ReadError) Error() string {
	return "case read failed: " + string(e.Failure) + " (" + e.RawCode + ")"
}

// TransportClass is what a connector saw on the wire for one write, before Execution classifies it (PERD 27.1, E10). The string values are the ones of
// execution/controller.TransportClass; a test in that package keeps the two lists identical, because a connector must not import execution.
type TransportClass string

// Every class a write connector can report.
const (
	ClassAck2xx          TransportClass = "ACK_2XX"
	ClassVersionConflict TransportClass = "VERSION_CONFLICT_409_412"
	ClassDuplicate409    TransportClass = "DUPLICATE_409_SAME_KEY"
	// ClassDuplicateCreate: the target refused a create conditional on absence because it already holds a record for the subject and epoch under another key (412 PRECONDITION_FAILED).
	ClassDuplicateCreate TransportClass = "DUPLICATE_CREATE"
	ClassRejected4xx     TransportClass = "REJECTED_4XX"
	ClassTimeout         TransportClass = "TIMEOUT"
	ClassConnectionReset TransportClass = "CONNECTION_RESET"
	ClassServer5xx       TransportClass = "SERVER_5XX"
	ClassNoResponse      TransportClass = "NO_RESPONSE"
	ClassDefect          TransportClass = "ADAPTER_NON_RETRYABLE_DEFECT"
)

// RawCodeNoAdapter is the defect a connector (or a dispatcher over none) reports for an archetype it does not implement: there is no call to make (REQ-CAP-002).
const RawCodeNoAdapter = "NO_ADAPTER_FOR_CAPABILITY"

// ActionRequest is one operation of one archetype, as the Dispatcher hands it to the connector. Params are the plan's parameters, validated by the connector against its own operation: a
// parameter it does not know, or lacks, is a defect and never a call. ExpectedVersionTokens are the versions the grant was issued against, for a conditional write.
type ActionRequest struct {
	Archetype             Archetype
	IdempotencyKey        string
	TenantID              string
	PrincipalID           string
	TargetRef             string
	ExpectedVersionTokens []string
	Params                map[string]any
	Timeout               time.Duration
}

// ActionResult is the connector's report of one write. It never decides what the write meant: Execution classifies it and Outcome verifies it (INV-04, AGENT-21). A write is never retried
// inside the connector (REQ-EXE-006).
type ActionResult struct {
	Class TransportClass
	// ExternalAck is the target's own reference, the existing one on a replay (REQ-EXE-007). It is empty when the target answered with a semantic PENDING and created nothing.
	ExternalAck string
	// RawCode keeps the raw status next to its mapping (REQ-EXE-007). It is never a free-text message.
	RawCode string
	// KeyCollision is true when the target refused the same idempotency key with a different payload (EC-E06).
	KeyCollision bool
}

// ActionConnector runs the operation of an archetype on a target (A1052, A1071). It makes exactly one call per Perform.
type ActionConnector interface {
	// Supports reports whether the connector implements the archetype. A connector that does not is never called for it.
	Supports(a Archetype) bool
	// Perform runs one operation. A request it cannot make (an unknown or missing parameter, a conditional write with no expected version, a target that is not the grant's) is a
	// ClassDefect result and no call.
	Perform(ctx context.Context, req ActionRequest) ActionResult
}

// RevalidationRequest is what E7 asks of the connector: re-read exactly what the capability's revalidation reads name, fresh, and compare with what the grant was issued against.
type RevalidationRequest struct {
	Archetype             Archetype
	TenantID              string
	PrincipalID           string
	TargetRef             string
	ExpectedVersionTokens []string
	Params                map[string]any
}

// Revalidation is the connector's answer: whether the target still matches, and the names of the facts that changed.
type Revalidation struct {
	Passed       bool
	ChangedFacts []string
}

// TargetRecord is one record of the target as a read returns it. Status and OwnerQueue are the target's own words; the core compares them, it does not interpret them.
type TargetRecord struct {
	Ref            string
	Reference      string
	Status         string
	OwnerQueue     string
	VersionToken   string
	IdempotencyKey string
	TenantID       string
}

// TargetPage is a page of target records. Complete is the explicit completeness marker: an empty page with Complete=true means "no such record", an incomplete page means "do not conclude
// absence".
type TargetPage struct {
	Items    []TargetRecord
	Complete bool
}

// TargetRecordReader is the read half of a connector, used to revalidate before a write and to verify after it (INV-04, INV-38). Every read is fresh and scoped to the tenant.
type TargetRecordReader interface {
	// Revalidate answers a RevalidationRequest. A read that cannot be made is an error, never a pass.
	Revalidate(ctx context.Context, req RevalidationRequest) (Revalidation, error)
	// FindByKey reads the records an idempotency key created.
	FindByKey(ctx context.Context, tenantID, idempotencyKey string) (TargetPage, error)
}

// SourceRequest is one read of a source the pack declares: the source id, the scope, the subject and a query. There is no global search.
type SourceRequest struct {
	Source     string
	Scope      Scope
	SubjectRef string
	Query      map[string]string
}

// SourceRecord is one piece of evidence a source returned, with the provenance of the bytes it came from.
type SourceRecord struct {
	Ref        string
	Fields     map[string]string
	Provenance Provenance
}

// SourcePage is a page of source records with the explicit completeness marker, as TargetPage.
type SourcePage struct {
	Items      []SourceRecord
	Complete   bool
	NextCursor string
	Provenance Provenance
}

// SourceReader reads the source records of a subject (A1052). The evidence topology is the sources the pack declares: the Evidence Layer asks for a source by its id and never by a
// connector's type. UNKNOWN and UNAVAILABLE are real answers: a failed read is a *ReadError.
type SourceReader interface {
	ReadSource(ctx context.Context, req SourceRequest) (SourcePage, error)
}
