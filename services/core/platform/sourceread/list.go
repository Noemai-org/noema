package sourceread

import (
	"context"
	"encoding/json"
	"time"
)

// ListRequest asks one source for every record of one kind it holds about one subject (EVD-07 slice 4; A1399, A1766). Target names the pack's source and the kind of the records listed, both from
// settings: one source may keep several lists. The core names no source and no kind (INV-14).
type ListRequest struct {
	Target     Target
	SubjectRef string // the reference the source keeps the records under: a pack subject, or the id of a record of another list
}

// Listed is one record as the source gives it. The connector translates and judges nothing: every rule about a record is the core's.
type Listed struct {
	ID          string
	SubjectRef  string // what the source says the record is about
	TenantID    string
	PrincipalID string // empty when the source keeps none for this kind of record
	Status      string // the source's own word, never read here; empty when the kind has none
	Epoch       int64  // the logical resolution epoch the record was made under; 0 when the kind has none
	At          time.Time
	Row         json.RawMessage // one JSON object, the record as evidence holds it (A1342)
}

// List is one answer: the records, and the source's own word on whether that is all of them. NextCursor is where the source says more follow.
type List struct {
	Provenance Provenance
	Complete   bool
	NextCursor string
	Records    []Listed
}

// Lister is the port of the record lists. A failure is a *ReadError, never an empty List. At is zero when the source's time cannot be read.
type Lister interface {
	List(ctx context.Context, scope Scope, req ListRequest) (List, error)
}

// Validate refuses a request the core should never have built.
func (r ListRequest) Validate() error {
	switch "" {
	case r.Target.Source:
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:TARGET"}
	case r.Target.ResourceKind:
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:TARGET"}
	case r.SubjectRef:
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:SUBJECT_REF"}
	}
	return nil
}
