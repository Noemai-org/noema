package portread

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters"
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
	// ReadCapability is the pack's read capability this source is read through, whose circuit guards the read (CAP-01, A1548). Required when the reader has Circuits.
	ReadCapability string
}

// Sources are the sources one transaction is read from. Finality is the source of the item made from the destination's answer, with no port of its own (A1250); with none the reader records
// no such item, and the composition refuses to start without one.
type Sources struct{ Primary, Switch, Destination, Finality Source }

// Recorder is the part of layer.Builder the reader uses.
type Recorder interface {
	Record(ctx context.Context, o layer.Observation) (layer.Item, error)
}

// Reader reads the case lists and the epoch through the adapter-typed ports, until slice 4 of EVD-07 gives the generic port its role-keyed list form. The transaction is TransactionReader's.
type Reader struct {
	Rec         Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each port call; from configuration, zero refuses every read (AGENT-16)
	// DataSource and Synthetic label a read that failed and so has no provenance (for example "stand-in", true). A successful read carries the adapter's
	// own provenance label instead.
	DataSource string
	Synthetic  bool

	// Cases and CaseRecords are the stand-in's ports; CaseSources the pack's descriptors; MaxPayloadBytes the size limit of one list payload, from configuration: zero refuses ReadCases (no
	// default, AGENT-16).
	Cases       adapters.Case
	CaseRecords adapters.CaseRecords
	CaseSources CaseSources
	// SubjectKind is the resource kind a case names its subject by: a case is stored under `<kind>:<id>` (A1313), so the case lists are asked for and read under that reference. Empty: the id alone.
	SubjectKind     string
	MaxPayloadBytes int

	// terminal are the statuses the pack declares terminal, once WithTerminalStatuses has set them (NextEpoch only).
	terminal         []string
	terminalDeclared bool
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
func (r *Reader) unusable(o layer.Observation, p adapters.Provenance, class layer.ReadClass) layer.Observation {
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
func (r *Reader) answered(o layer.Observation, p adapters.Provenance, effective time.Time, determinate bool, payload map[string]any) layer.Observation {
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

// malformed is an answer the port returned but this reader cannot use (a field that does not parse, a reference for another transaction): UNKNOWN.
func (r *Reader) malformed(o layer.Observation, p adapters.Provenance) layer.Observation {
	return r.unusable(o, p, layer.ReadMalformed)
}

// PortScoped gives the Reader's case-list read the generic port's Scope (A1766, A1800): readseal takes sourceread.Scope and imports nothing from the connector layer. It copies the two members
// and changes nothing else; it goes with slice 4.
type PortScoped struct{ Reader *Reader }

// ReadCases is Reader.ReadCases with the port's Scope.
func (p PortScoped) ReadCases(ctx context.Context, scope sourceread.Scope, correlationID, transactionRef string) ([]layer.Item, error) {
	return p.Reader.ReadCases(ctx, adapters.Scope{TenantID: scope.TenantID, PrincipalID: scope.PrincipalID}, correlationID, transactionRef)
}
