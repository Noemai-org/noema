// Package entityread reads the evidence of a pack whose subject is one record of a connector's entity (GW1, A1359; REQ-CTX-001, REQ-CTX-004; INV-12, INV-14, INV-19). It is the read of a
// pack whose subject is one record the connector holds: the connector answers for each evidence entity the pack's descriptors name, the answer is recorded as one evidence item per entity, and the
// pack's mapping reads the item. Which entities, which sources and which scope the items are recorded under come from the pack; nothing here names an industry.
//
// May import: evidence/layer, evidence/portread, internal/contracts, platform/clock.
package entityread

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Noemai-org/noema/services/core/evidence/layer"
	"github.com/Noemai-org/noema/services/core/evidence/portread"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
)

const prefix = "entityread: "

var (
	refRe       = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
	principalRe = regexp.MustCompile(`^usr_[0-9A-Za-z]{2,32}$`)
	hashRe      = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	kindRe      = regexp.MustCompile(`^[a-z][a-z0-9]*\.[a-z][a-z0-9_]*$`)
	readByOK    = map[string]bool{"TRUST": true, "OUTCOME": true, "RESOLUTION": true, "EXECUTION_REVALIDATION": true}
)

// Reading is what one read of one entity of one subject came to: its rows (none is a real answer), the target's own time and the hash of the bytes received.
type Reading struct {
	Rows      []map[string]any
	AsOf      string
	RawHash   string
	Synthetic bool
}

// Scope is whose read this is: the authenticated session's tenant and principal, never taken from model output or user text (INV-12, AGENT-10). The composition converts the port's own scope to it.
type Scope struct{ TenantID, PrincipalID string }

// Connector reads one entity about one subject, for one tenant, with a read credential and no other.
type Connector interface {
	ReadEntity(ctx context.Context, tenant contracts.CommonV1TenantId, entity, subjectRef string) (Reading, error)
}

// Versions is the optional port that gives the version token of one subject in the target's own account (A1425): the connector's own state read, with the read credential, for the tenant asked.
// The token is opaque and is passed on as the target gave it.
type Versions interface {
	VersionToken(ctx context.Context, tenant, subjectRef string) (string, error)
}

// Entity is one evidence entity of the pack: its name at the connector, the source its descriptor gives and the scope prefix its items are recorded under (the pack's own convention, so the
// policy and the mapping find them).
type Entity struct {
	Name        string
	ScopePrefix string
	Source      portread.Source
}

// Reader is readseal.Transactions for such a pack. Every field is required.
type Reader struct {
	Connector Connector
	// SubjectKind is the resource kind of the subject: the connector is asked for `<kind>:<id>`.
	SubjectKind string
	Entities    []Entity
	Rec         portread.Recorder
	Clock       clock.Clock
	ReadBy      string        // TRUST, OUTCOME, RESOLUTION or EXECUTION_REVALIDATION
	ReadTimeout time.Duration // the deadline of each connector call; from configuration, zero refuses every read (AGENT-16)
	// DataSource labels a read that failed and so has no provenance of its own; a read that answered carries the connector's.
	DataSource string
	// Versions, when given, adds the target's version token and the answered marker (`version_token`, `complete`) to the payload of a row that was read, the keys a mapping's target version reads.
	// Without it the payload is the row alone.
	Versions Versions
}

func (r *Reader) configured() error {
	switch {
	case r == nil || r.Connector == nil || r.Rec == nil || r.Clock == nil || len(r.Entities) == 0 || !kindRe.MatchString(r.SubjectKind) || r.DataSource == "":
		return errors.New(prefix + "the reader is not fully configured")
	case r.ReadTimeout <= 0:
		return errors.New(prefix + "the reader needs a positive read timeout from configuration")
	case !readByOK[r.ReadBy]:
		return fmt.Errorf("%sread_by %q is not allowed", prefix, r.ReadBy)
	}
	for _, e := range r.Entities {
		if e.Name == "" || e.ScopePrefix == "" || e.Source.ID == "" || e.Source.Limit <= 0 || e.Source.Sensitivity == "" {
			return errors.New(prefix + "an entity is not fully configured")
		}
	}
	return nil
}

// ReadTransaction reads every entity of the subject and records one item for each, as the session's tenant. A connector that cannot answer is not an error of this call: it becomes an item
// whose status says so (INV-19). An error is returned only for a request or configuration refused before reading, and for a failure to record (nothing further is read after it, EC-E16).
func (r *Reader) ReadTransaction(ctx context.Context, scope Scope, correlationID, subjectID string) ([]layer.Item, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New(prefix + "the context needs a deadline")
	}
	if err := r.configured(); err != nil {
		return nil, err
	}
	if scope.TenantID == "" {
		return nil, errors.New(prefix + "the session has no tenant")
	}
	if !principalRe.MatchString(scope.PrincipalID) {
		return nil, errors.New(prefix + "the session's principal does not match the contract")
	}
	if !refRe.MatchString(subjectID) {
		return nil, errors.New(prefix + "the subject reference does not match the contract")
	}
	if correlationID == "" {
		return nil, errors.New(prefix + "a correlation id is required")
	}
	var items []layer.Item
	for _, e := range r.Entities {
		o := layer.Observation{TenantID: scope.TenantID, CorrelationID: correlationID, Source: e.Source.ID, SourceRecordID: subjectID, ReadBy: r.ReadBy,
			AuthorityClass: authorityClass(e.Source), ResourceScope: e.ScopePrefix + subjectID, PrincipalScope: scope.PrincipalID, Sensitivity: e.Source.Sensitivity,
			Src: layer.Source{Authority: e.Source.Authority, SourceLimit: e.Source.Limit}}
		item, err := r.Rec.Record(ctx, r.read(ctx, scope, e, o, subjectID))
		if err != nil {
			return items, fmt.Errorf("%srecord: %w", prefix, err)
		}
		items = append(items, item)
	}
	return items, nil
}

func (r *Reader) read(ctx context.Context, scope Scope, e Entity, o layer.Observation, id string) layer.Observation {
	cctx, cancel := context.WithTimeout(ctx, r.ReadTimeout)
	defer cancel()
	// A1425: no answer, an empty token or one with a control character is no token, and the read is not complete, so no grant can be issued from it (INV-19). It is asked before the row (INV-17):
	// a change in between leaves the older token, which makes a grant stale, never the newer one, which would hide the change.
	var token string
	versioned := false
	if r.Versions != nil {
		tok, verr := r.Versions.VersionToken(cctx, scope.TenantID, r.SubjectKind+":"+id)
		token, versioned = tok, verr == nil && tok != "" && !strings.ContainsFunc(tok, unicode.IsControl)
	}
	got, err := r.Connector.ReadEntity(cctx, contracts.CommonV1TenantId(scope.TenantID), e.Name, r.SubjectKind+":"+id)
	if err != nil {
		o.Read = layer.Read{Class: layer.ClassifyError(err), ReadAt: r.Clock.Now()}
		o.RawHash, o.NoBytes = layer.BodyOf(err)
		o.DataSource, o.Synthetic = r.DataSource, true
		return o
	}
	at, perr := time.Parse(time.RFC3339Nano, got.AsOf)
	if perr != nil || len(got.Rows) > 1 || !hashRe.MatchString(got.RawHash) || !got.Synthetic {
		o.Read = layer.Read{Class: layer.ReadMalformed, ReadAt: r.Clock.Now()}
		o.NoBytes = true
		o.DataSource, o.Synthetic = r.DataSource, true
		return o
	}
	payload := map[string]any{}
	for k, v := range firstRow(got.Rows) {
		payload[k] = v
	}
	if r.Versions != nil && len(got.Rows) == 1 {
		if payload["complete"] = versioned; versioned {
			payload["version_token"] = token
		}
	}
	o.RawHash, o.DataSource, o.Synthetic, o.EffectiveAt, o.Payload = got.RawHash, r.DataSource, true, at.UTC(), payload
	// An absent row is an absence, never a fact (INV-19): it is recorded, and it is not determinate.
	o.Read = layer.Read{Class: layer.ReadOK, Determinate: len(got.Rows) == 1, ReadAt: r.Clock.Now()}
	return o
}

func firstRow(rows []map[string]any) map[string]any {
	if len(rows) == 0 {
		return nil
	}
	return rows[0]
}

func authorityClass(s portread.Source) string {
	switch s.Authority {
	case layer.AuthAuthoritative:
		return "AUTHORITATIVE_FOR:" + s.Fact
	case layer.AuthCorroborating:
		return "CORROBORATING_FOR:" + s.Fact
	}
	return "NONE"
}
