package handoffconn

import (
	"context"
	"errors"
	"strings"

	"github.com/Noemai-org/noema/services/core/execution/controller"
	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/connectorsdk"
)

// The answers of the source, in the contract's words (INV-37).
const (
	found  = "FOUND"
	absent = "ABSENT_AUTHORITATIVE"
	notYet = "NOT_YET_KNOWN"
)

// idField is the field of a row that names the effect.
const idField = "effect_ref"

// ErrNotHandoff is a read of something that is not the handoff entity or not a handoff reference.
var ErrNotHandoff = errors.New("the read is not of a handoff")

// Source answers the Outcome read-back of a delivered handoff from the connector's find_effect, by idempotency key (INV-19, INV-38). It satisfies evidence/effectread.Source without importing it.
type Source struct {
	Registry *Registry
	Entity   string // the evidence entity of the binding; another is refused
	// ConnectorOf gives the connector the handoff was sent through.
	ConnectorOf func(ctx context.Context, tenant contracts.CommonV1TenantId, handoffRef string) (connectorID string, err error)
	// Quals reads the signed qualification record of the connector and the handoff command, and Clock says when it is read. A connector's "absent" is an absence only if that record allows it now (A1900,
	// AGENTS section 14: a connector is never trusted on its own description). With either missing, or a record that cannot be read, an "absent" is NOT_YET_KNOWN.
	Quals controller.Qualifier
	Clock clock.Clock
}

// EffectRows asks the handoff's own connector for the effect under the key. ref is the subject noema.handoff:<handoff_ref>. FOUND is one row of what find_effect gave. A connector that cannot be
// looked up, that this deployment does not name or that does not know is NOT_YET_KNOWN: never an absence, which only the connector's own proof gives.
func (s Source) EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (class, id string, rows []map[string]any, err error) {
	handoff, ok := strings.CutPrefix(ref, subjectPrefix)
	if !ok || !params[handoffParam].MatchString(handoff) || s.Entity == "" || entity != s.Entity || s.ConnectorOf == nil {
		return notYet, idField, nil, ErrNotHandoff
	}
	connectorID, err := s.ConnectorOf(ctx, tenant, handoff)
	if err != nil {
		return notYet, idField, nil, nil
	}
	c, ok := s.Registry.Connector(tenant, connectorID)
	if !ok {
		return notYet, idField, nil, nil
	}
	f := connectorsdk.ClassifyFind(c.FindEffect(ctx, contracts.ActionConnectorV1FindEffectRequest{SchemaVersion: contractVersion, Operation: "find_effect", Kind: "request", TenantId: tenant,
		SubjectRef: contracts.CommonV1ResourceRef(ref), IdempotencyKey: contracts.CommonV1IdempotencyKeyId(key)}))
	switch {
	case f.Kind == connectorsdk.FindAbsent:
		if !s.mayProveAbsence(ctx, tenant, connectorID) {
			return notYet, idField, nil, nil
		}
		return absent, idField, nil, nil
	case f.Kind != connectorsdk.FindFound || f.Effect.Command != command:
		return notYet, idField, nil, nil
	}
	return found, idField, []map[string]any{{idField: f.Effect.EffectRef, handoffParam: handoff, "command": f.Effect.Command, "applied_at": string(f.Effect.AppliedAt)}}, nil
}

// mayProveAbsence is whether the signed qualification record of the connector and the handoff command allows its "absent" to stand now. No reader, no clock, no record, a record that cannot be read,
// one that lists NO_AUTHORITATIVE_ABSENCE and an expired one all say no.
func (s Source) mayProveAbsence(ctx context.Context, tenant contracts.CommonV1TenantId, connectorID string) bool {
	if s.Quals == nil || s.Clock == nil {
		return false
	}
	q, err := s.Quals.Qualification(ctx, string(tenant), connectorID, command)
	return err == nil && q.ProvesAbsence(s.Clock.Now())
}
