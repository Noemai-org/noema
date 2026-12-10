// Package ports holds the generic ports of the core (A1052; INV-14, REQ-NFR-006): the vocabulary a read or a write across the connector boundary is made of, the two ports
// (ActionConnector, TargetRecordReader; the source read is platform/sourceread's SourceReader, A1083) and the four neutral archetypes (A1071). It names no industry, no country and no pack id. The connectors under `adapters/<target>/`
// implement the ports; Execution and Evidence depend on this package and never on a connector.
//
// May import: the standard library and platform/sourceread. Must never: import a connector, a power (trust, execution, outcome, record) or the contracts.
package ports

import (
	"context"
	"time"

	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// Scope, Provenance, ReadFailure and ReadError are the read vocabulary of platform/sourceread (EVD-07, A5, A1083): one definition for the Evidence Layer and the connectors. The aliases let a
// connector name them from this package without a second copy.
type (
	Scope       = sourceread.Scope
	Provenance  = sourceread.Provenance
	ReadFailure = sourceread.ReadFailure
	ReadError   = sourceread.ReadError
)

// Every read failure.
const (
	ReadUnavailable  = sourceread.ReadUnavailable
	ReadNotFound     = sourceread.ReadNotFound
	ReadInvalid      = sourceread.ReadInvalid
	ReadUnauthorized = sourceread.ReadUnauthorized
	ReadMalformed    = sourceread.ReadMalformed
)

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
