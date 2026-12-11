package gwsyn

// The read source behind the Evidence Layer's generic port (EVD-07, A1117; REQ-CTX-001; INV-11, INV-12, INV-19, INV-37). It turns the connector's reading of one entity about one
// subject into a sourceread.Answer, so the core never sees the target's shapes. SYNTHETIC.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/Noemai-org/noema/services/core/adapters/native"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/sourceread"
)

// Owns says whether the subject is the scope's principal's. The synthetic target keeps tenants apart and knows no person, so the composition says whose each subject is.
type Owns func(ctx context.Context, scope sourceread.Scope, subjectRef string) (bool, error)

// pending is the entry state that can still change, so a row that holds it settles nothing (INV-19).
const pending = "PENDING"

// Source is the gwsyn read source of one tenant.
type Source struct {
	tenant   contracts.CommonV1TenantId
	reader   *native.Connector
	targets  map[sourceread.Target]string
	entities map[string]native.Entity
	owns     Owns
}

var _ sourceread.SourceReader = (*Source)(nil)

// NewSource builds the source. targets says which entity of the binding each pack-declared target reads. A source with no ownership check, no target, or a target that does not
// match its entity's kind is not built.
func NewSource(tenant contracts.CommonV1TenantId, c *native.Connector, targets map[sourceread.Target]string, owns Owns) (*Source, error) {
	b, err := native.ParseBinding(binding)
	if err != nil {
		return nil, err
	}
	if tenant == "" || c == nil || owns == nil || len(targets) == 0 {
		return nil, errors.New("gwsyn: a source needs a tenant, a connector, its targets and an ownership check")
	}
	held := make(map[sourceread.Target]string, len(targets))
	for t, entity := range targets {
		if spec, known := b.Entities[entity]; !known || t.Source == "" || t.ResourceKind != spec.Kind {
			return nil, errors.New("gwsyn: a target does not match an entity of the binding")
		}
		held[t] = entity
	}
	return &Source{tenant: tenant, reader: c, targets: held, entities: b.Entities, owns: owns}, nil
}

// Read answers one target about one subject. Everything about the scope is settled before the target is called.
func (s *Source) Read(ctx context.Context, scope sourceread.Scope, target sourceread.Target, subjectRef string) (sourceread.Answer, error) {
	var none sourceread.Answer
	if err := scope.Validate(); err != nil {
		return none, err
	}
	if scope.TenantID != string(s.tenant) {
		return none, &sourceread.ReadError{Failure: sourceread.ReadUnauthorized, RawCode: "SOURCE:TENANT"}
	}
	entity, known := s.targets[target]
	if !known {
		return none, sourceread.Invalid("TARGET")
	}
	kind, id, found := strings.Cut(subjectRef, ":")
	if !found || id == "" || kind != target.ResourceKind {
		return none, sourceread.Invalid("SUBJECT")
	}
	mine, err := s.owns(ctx, scope, subjectRef)
	if err != nil {
		return none, &sourceread.ReadError{Failure: sourceread.ReadUnavailable, RawCode: "SOURCE:OWNERSHIP"}
	}
	if !mine {
		return none, &sourceread.ReadError{Failure: sourceread.ReadNotFound, RawCode: "SOURCE:NOT_IN_SCOPE"}
	}
	got, err := s.reader.Read(ctx, s.tenant, entity, subjectRef)
	if err != nil {
		// The connector's error does not say whether the record exists, so this is never "not found" (PERD 34.4).
		return none, &sourceread.ReadError{Failure: sourceread.ReadUnavailable, RawCode: "SOURCE:READ"}
	}
	return answer(s.entities[entity], target.Source, subjectRef, got), nil
}

// answer is the port's answer for a reading. The subject's own row is the payload; the other rows are the corrections of it.
func answer(spec native.Entity, source, subjectRef string, got native.Reading) sourceread.Answer {
	p := sourceread.Provenance{RawHash: got.RawHash, DataSource: source, Synthetic: got.Synthetic}
	at, err := time.Parse(time.RFC3339, got.AsOf)
	if err != nil {
		return sourceread.Answer{Malformed: true, Provenance: p}
	}
	out := sourceread.Answer{Provenance: p, EffectiveAt: at, Complete: true, Empty: len(got.Rows) == 0}
	settled := true
	for _, row := range got.Rows {
		ref, ok := row[spec.IDField].(string)
		if !ok {
			return sourceread.Answer{Malformed: true, Provenance: p}
		}
		out.Rows = append(out.Rows, row)
		out.Keys = append(out.Keys, ref)
		if row["status"] == pending {
			settled = false
		}
		if ref != subjectRef {
			continue
		}
		for field := range spec.Fields { // the connector leaves out a state it does not know: schema drift is MALFORMED, never a record with a gap
			if _, present := row[field]; !present {
				return sourceread.Answer{Malformed: true, Provenance: p}
			}
		}
		out.Payload = row
	}
	out.Determinate = out.Payload != nil && settled
	return out
}
