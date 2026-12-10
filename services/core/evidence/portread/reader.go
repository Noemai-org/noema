package portread

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

const prefix = "portread: "

var (
	recordRefRe    = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	resourceKindRe = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	principalRe    = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	packIDRe       = regexp.MustCompile(`^[a-z][a-z0-9]*(\.[a-z][a-z0-9_]*)+$`)
	sensitivityRe  = regexp.MustCompile(`^S[0-9]_[a-z][a-z0-9_]*$`)
	readByAllowed  = map[string]bool{"TRUST": true, "OUTCOME": true, "RESOLUTION": true, "EXECUTION_REVALIDATION": true}
)

// Source is what the pack's evidence-source descriptor says about one source, handed in by the caller. Nothing here comes from adapter code (SoT 14).
type Source struct {
	ID           string          // the PackId of the evidence-source
	Fact         string          // the fact the source is authoritative or corroborating for; empty only for Authority NONE
	Authority    layer.Authority // from the descriptor
	Limit        time.Duration   // freshness_sla_seconds
	Sensitivity  string          // from the descriptor, for example S3_financial_pii
	ResourceKind string          // the pack's resource kind for the thing read, <vertical>.<kind>
}

// Sources are the pack-declared sources one subject is read from, in the order they are read and recorded. The core knows no role of them: the pack's evidence mapping names them.
type Sources []Source

// ListSources are the two list sources of a list read: the primary list (the subject's records) and the dependent list (the records of each primary record). They may name the same
// source id; the resource kinds tell the two lists apart.
type ListSources struct{ Primary, Dependent Source }

// Recorder is the part of layer.Builder the reader uses.
type Recorder interface {
	Record(ctx context.Context, o layer.Observation) (layer.Item, error)
}

// Reader reads the pack-declared sources through one SourceReader and records evidence. Every field of the transaction read is required.
type Reader struct {
	Reads       sourceread.SourceReader
	Sources     Sources
	Rec         Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each port call; from configuration, zero refuses every read (AGENT-16)
	// DataSource and Synthetic label a read that failed and so has no provenance (for example "stand-in", true). A successful read carries the adapter's
	// own provenance label instead.
	DataSource string
	Synthetic  bool

	// The list reads (ReadLists and NextEpoch only; ReadTransaction does not use them). Lists are the pack's descriptors; MaxPayloadBytes the size limit of one list payload, from
	// configuration: zero refuses ReadLists (no default, AGENT-16).
	Lists           ListSources
	MaxPayloadBytes int
}

func (s Source) check() error {
	switch {
	case !packIDRe.MatchString(s.ID):
		return fmt.Errorf("%ssource id %q is not a pack id", prefix, s.ID)
	case !resourceKindRe.MatchString(s.ResourceKind):
		return fmt.Errorf("%ssource %s has resource kind %q, want <vertical>.<kind>", prefix, s.ID, s.ResourceKind)
	case !sensitivityRe.MatchString(s.Sensitivity):
		return fmt.Errorf("%ssource %s has sensitivity %q", prefix, s.ID, s.Sensitivity)
	case s.Limit <= 0:
		return fmt.Errorf("%ssource %s has no positive freshness window", prefix, s.ID)
	}
	switch s.Authority {
	case layer.AuthAuthoritative, layer.AuthCorroborating:
		if s.Fact == "" {
			return fmt.Errorf("%ssource %s is authoritative or corroborating for no fact", prefix, s.ID)
		}
	case layer.AuthNone:
	default:
		return fmt.Errorf("%ssource %s has unknown authority %q", prefix, s.ID, s.Authority)
	}
	return nil
}

func (r *Reader) configured() error {
	switch {
	case r.Reads == nil || len(r.Sources) == 0 || r.Rec == nil || r.Clock == nil:
		return errors.New(prefix + "the reader is not fully configured")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case !readByAllowed[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, s := range r.Sources {
		if err := s.check(); err != nil {
			return err
		}
	}
	return nil
}

// ReadTransaction reads every source of the pack for one subject, in order, and records one evidence item for each. The scope is the
// authenticated session's tenant and principal and is passed to the ports unchanged. A port that cannot answer is not an error of this call: it becomes
// an item whose status says so (UNAVAILABLE, UNKNOWN or UNAUTHORIZED), and the other ports are still read. An error is returned only for a request or
// configuration the reader refuses before reading, and for a failure to record (the Record comes first: nothing further is read after it, EC-E16); the
// items recorded before that failure are returned with the error.
func (r *Reader) ReadTransaction(ctx context.Context, scope sourceread.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(prefix + "the context needs a deadline")
	}
	if err := r.configured(); err != nil {
		return nil, err
	}
	if err := scope.Validate(); err != nil {
		return nil, err
	}
	if !principalRe.MatchString(scope.PrincipalID) {
		return nil, fmt.Errorf("%sthe session's principal does not match the contract", prefix)
	}
	if !recordRefRe.MatchString(transactionRef) {
		return nil, fmt.Errorf("%sthe transaction reference does not match the contract", prefix)
	}
	if correlationID == "" {
		return nil, errors.New(prefix + "a correlation id is required")
	}
	base := func(s Source) layer.Observation {
		return layer.Observation{TenantID: scope.TenantID, CorrelationID: correlationID, Source: s.ID, SourceRecordID: transactionRef, ReadBy: r.ReadBy,
			AuthorityClass: authorityClass(s), ResourceScope: s.ResourceKind + ":" + transactionRef, PrincipalScope: scope.PrincipalID, Sensitivity: s.Sensitivity,
			Src: layer.Source{Authority: s.Authority, SourceLimit: s.Limit}, DataSource: r.DataSource, Synthetic: r.Synthetic}
	}
	steps := make([]func() layer.Observation, 0, len(r.Sources))
	for _, src := range r.Sources {
		steps = append(steps, func() layer.Observation { return r.record(ctx, scope, transactionRef, base(src)) })
	}
	var items []layer.Item
	for _, step := range steps {
		item, err := r.Rec.Record(ctx, step())
		if err != nil {
			return items, fmt.Errorf("%srecord: %w", prefix, err)
		}
		items = append(items, item)
	}
	return items, nil
}

func authorityClass(s Source) string {
	switch s.Authority {
	case layer.AuthAuthoritative:
		return "AUTHORITATIVE_FOR:" + s.Fact
	case layer.AuthCorroborating:
		return "CORROBORATING_FOR:" + s.Fact
	}
	return "NONE"
}

func (r *Reader) call(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, r.ReadTimeout)
}

// failed fills in an observation for a read that returned an error: the class, and either the hash of the bytes the adapter received or an explicit no-bytes.
func (r *Reader) failed(o layer.Observation, err error) layer.Observation {
	o.Read = layer.Read{Class: layer.ClassifyError(err), ReadAt: r.Clock.Now()}
	o.RawHash, o.NoBytes = layer.BodyOf(err)
	return o
}

// unusable fills in an observation for an answer that carries no usable payload: the source said it could not answer (a server-side failure), or the
// reader cannot use what arrived (MALFORMED). The adapter's hash is kept when its provenance is well formed; otherwise the read says no bytes were received.
func (r *Reader) unusable(o layer.Observation, p sourceread.Provenance, class layer.ReadClass) layer.Observation {
	o.Read = layer.Read{Class: class, ReadAt: r.Clock.Now()}
	if p.Validate() == nil {
		o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	} else {
		o.NoBytes = true
	}
	return o
}

// answered fills in an observation for an answer that arrived with a payload: the provenance is the adapter's, and a provenance that cannot back an item
// makes the read MALFORMED with no payload.
func (r *Reader) answered(o layer.Observation, p sourceread.Provenance, effective time.Time, determinate bool, payload map[string]any) layer.Observation {
	now := r.Clock.Now()
	if err := p.Validate(); err != nil {
		o.Read = layer.Read{Class: layer.ReadMalformed, ReadAt: now}
		o.NoBytes = true
		return o
	}
	o.RawHash, o.DataSource, o.Synthetic = p.RawHash, p.DataSource, p.Synthetic
	o.EffectiveAt = effective
	o.Payload = payload
	o.Read = layer.Read{Class: layer.ReadOK, Determinate: determinate, ReadAt: now}
	return o
}

// record reads one source and fills the observation from the normalised answer: what the answer says is unavailable, unusable, or a payload with its own effective time and its own
// word on whether it is final. The interpretation of the source's own shapes is the connector layer's (adapters), never this reader's.
func (r *Reader) record(ctx context.Context, scope sourceread.Scope, ref string, o layer.Observation) layer.Observation {
	cctx, cancel := r.call(ctx)
	defer cancel()
	got, err := r.Reads.Read(cctx, scope, sourceread.Target{Source: o.Source, ResourceKind: resourceKindOf(o)}, ref)
	switch {
	case err != nil:
		return r.failed(o, err)
	case got.Unavailable:
		return r.unavailable(o, got.Provenance)
	case got.Malformed:
		return r.malformed(o, got.Provenance)
	}
	effective := got.EffectiveAt
	if effective.IsZero() {
		effective = r.Clock.Now() // an empty answer carries no time of its own
	}
	return r.answered(o, got.Provenance, effective, got.Determinate, got.Payload)
}

// resourceKindOf is the resource kind of an observation's scope, "<kind>:<ref>" cut at the first colon.
func resourceKindOf(o layer.Observation) string {
	for i := 0; i < len(o.ResourceScope); i++ {
		if o.ResourceScope[i] == ':' {
			return o.ResourceScope[:i]
		}
	}
	return o.ResourceScope
}

func (r *Reader) unavailable(o layer.Observation, p sourceread.Provenance) layer.Observation {
	return r.unusable(o, p, layer.ReadServerError)
}

// malformed is an answer the port returned but this reader cannot use (a field that does not parse, a reference for another transaction): UNKNOWN.
func (r *Reader) malformed(o layer.Observation, p sourceread.Provenance) layer.Observation {
	return r.unusable(o, p, layer.ReadMalformed)
}
