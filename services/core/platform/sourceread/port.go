package sourceread

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"time"
)

// Scope is whose read this is, from the authenticated session only (INV-12, AGENT-10).
type Scope struct{ TenantID, PrincipalID string }

// Validate refuses a scope that would reach nothing in particular.
func (s Scope) Validate() error {
	if s.TenantID == "" || s.PrincipalID == "" {
		return &ReadError{Failure: FailureInvalid, RawCode: "SCOPE:INCOMPLETE"}
	}
	return nil
}

// Target is one read the pack declares: the pack's source id from a setting (the core names no source, A1250) and the resource kind of the subject reference `<kind>:<id>` (A1313).
type Target struct{ Source, ResourceKind string }

// Request asks one target about one subject and names every pack source the one answer must fill (A1250).
type Request struct {
	Target     Target
	SubjectRef string   // the whole reference `<kind>:<id>` (A1313)
	Fills      []string // pack source ids, one per expected Observation; at least one, none repeated
}

// Validate refuses a request the core should never have built: no target, a subject reference that is not of the target's kind, or a fill list that is empty, has an empty id or repeats one.
func (r Request) Validate() error {
	if r.Target.Source == "" || r.Target.ResourceKind == "" || strings.Contains(r.Target.ResourceKind, ":") {
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:TARGET"}
	}
	id, ok := strings.CutPrefix(r.SubjectRef, r.Target.ResourceKind+":")
	if !ok || id == "" || strings.Contains(id, ":") {
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:SUBJECT_REF"}
	}
	if len(r.Fills) == 0 {
		return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:FILLS"}
	}
	seen := make(map[string]bool, len(r.Fills))
	for _, f := range r.Fills {
		if f == "" || seen[f] {
			return &ReadError{Failure: FailureInvalid, RawCode: "REQUEST:FILLS"}
		}
		seen[f] = true
	}
	return nil
}

// Provenance is the one set of bytes the target returned; every Observation of an Answer shares it.
type Provenance struct {
	RawHash    string // "sha256:" + 64 lower-case hex of the bytes received
	DataSource string
	Synthetic  bool // AGENT-25
}

var rawHashPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// Validate refuses a provenance that cannot back an evidence item: no wire hash, or data that is not labelled synthetic. It is the connector layer's rule on main (adapters.Provenance), carried over.
func (p Provenance) Validate() error {
	if !rawHashPattern.MatchString(p.RawHash) {
		return &ReadError{Failure: FailureMalformed, RawCode: "PROVENANCE:RAW_HASH"}
	}
	if p.DataSource == "" || !p.Synthetic {
		return &ReadError{Failure: FailureMalformed, RawCode: "PROVENANCE:LABEL", RawHash: p.RawHash}
	}
	return nil
}

// Observation is one evidence item's worth of an answer.
type Observation struct {
	Source      string    // one of Request.Fills, each exactly once
	RecordRef   string    // must equal Request.SubjectRef (A1313)
	EffectiveAt time.Time // the target's own time
	// Final is the connector's own terminal judgement (A148, A1252 note 3; A1800 answer 5): the core adds no state list. False is never KNOWN.
	Final bool
	// Complete says nothing was truncated, paged or over size (A1252). False is never KNOWN.
	Complete bool
	// Payload is one JSON object, passed on as the target gave it; no member added or invented (A1342). json.RawMessage, never a map of any (AGENTS section 7; A1800 answer 7).
	Payload json.RawMessage
}

// Answer carries one or more observations from one read (A1766 item 1).
type Answer struct {
	Provenance   Provenance
	Observations []Observation
}

// Reader is the port every evidence read goes through. A failure is a *ReadError, never an empty Answer.
type Reader interface {
	Read(ctx context.Context, scope Scope, req Request) (Answer, error)
}

// Versions is the optional capability of A1425: the target's own version token for one subject, opaque text. The evidence reader takes it as its own field; a nil field means no token.
type Versions interface {
	VersionToken(ctx context.Context, scope Scope, target Target, subjectRef string) (string, error)
}

// ReadFailure is the closed failure set; the core classifies on it, never on a string prefix of RawCode.
type ReadFailure string

// Every read failure. The set is closed: Known says whether a value is one of them, and anything else is read as MALFORMED.
const (
	FailureUnavailable  ReadFailure = "UNAVAILABLE"  // 5xx, a reset, no response
	FailureTimeout      ReadFailure = "TIMEOUT"      // the target did not answer in time
	FailureRateLimited  ReadFailure = "RATE_LIMITED" // 429, or a Retry-After the target sent
	FailureNotFound     ReadFailure = "NOT_FOUND"    // the subject is not in this scope
	FailureInvalid      ReadFailure = "INVALID"      // the core or the connector built a bad query
	FailureUnauthorized ReadFailure = "UNAUTHORIZED" // the connector's credential or scope is refused
	FailureMalformed    ReadFailure = "MALFORMED"    // bytes arrived that cannot be read as the answer asked for: UNKNOWN (A1800 answer 6)
)

// Failures lists the closed set, in the order above.
func Failures() []ReadFailure {
	return []ReadFailure{FailureUnavailable, FailureTimeout, FailureRateLimited, FailureNotFound, FailureInvalid, FailureUnauthorized, FailureMalformed}
}

// Known says whether f is one of the closed set.
func (f ReadFailure) Known() bool {
	for _, k := range Failures() {
		if f == k {
			return true
		}
	}
	return false
}

// ReadError is the one error of the port. It carries no response body and no credential.
type ReadError struct {
	Failure    ReadFailure
	RawCode    string        // diagnostic only (AGENT-13); never classified on
	RetryAfter time.Duration // recorded, never acted on by the reader
	RawHash    string        // set only when bytes arrived
}

func (e *ReadError) Error() string {
	return "source read failed: " + string(e.Failure) + " (" + e.RawCode + ")"
}

// PortError makes *ReadError a Carrier of itself.
func (e *ReadError) PortError() *ReadError { return e }

// Carrier is how a connector's own error type crosses the port without the core importing the connector layer: the connector's error answers the port's ReadError it stands for. A nil
// answer means the error carries no read failure. This is the bridge of the design note's slice 1; it goes when every connector returns *ReadError itself.
type Carrier interface {
	PortError() *ReadError
}

// ErrorOf finds the port's ReadError in err's chain, or nil when there is none. A typed nil carrier answers nil (each PortError guards its nil receiver): it carries no failure to read.
func ErrorOf(err error) *ReadError {
	var c Carrier
	if !errors.As(err, &c) {
		return nil
	}
	return c.PortError()
}

// Check holds an answer to the request it answers (the reader rules of the design note, checked in the core, never trusted from the connector). The request must be valid. Each observation's
// Source is one of Fills and each fill is answered exactly once; every RecordRef is the request's SubjectRef; every payload is one JSON object; the provenance holds. A break of any of these is
// MALFORMED for the whole answer (A1800 answer 6: a repeated record, such as a correction row, is MALFORMED), so an empty Answer is never a reading.
func Check(req Request, ans Answer) error {
	if err := req.Validate(); err != nil {
		return err
	}
	if err := ans.Provenance.Validate(); err != nil {
		return err
	}
	malformed := func(what string) error {
		return &ReadError{Failure: FailureMalformed, RawCode: "ANSWER:" + what, RawHash: ans.Provenance.RawHash}
	}
	if len(ans.Observations) != len(req.Fills) {
		return malformed("FILLS")
	}
	want := make(map[string]bool, len(req.Fills))
	for _, f := range req.Fills {
		want[f] = true
	}
	for _, o := range ans.Observations {
		if !want[o.Source] {
			return malformed("FILLS")
		}
		delete(want, o.Source)
		if o.RecordRef != req.SubjectRef {
			return malformed("RECORD_REF")
		}
		if !oneObject(o.Payload) {
			return malformed("PAYLOAD")
		}
	}
	return nil
}

// oneObject says that b is exactly one JSON object.
func oneObject(b json.RawMessage) bool {
	t := bytes.TrimLeft(b, " \t\r\n")
	return len(t) > 0 && t[0] == '{' && json.Valid(b)
}
