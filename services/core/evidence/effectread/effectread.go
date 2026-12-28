// Package effectread serves one evidence entity of a governed capability to the Outcome verifier from the target's own find_effect (GW1, A1326 gap 8; REQ-VER-001, REQ-CAP-007; INV-19, INV-37, INV-38).
// The verdict of a governed write is read from that answer, by idempotency key, with the read credential; it is never read from a state read. It imports no connector: the source is an interface of
// plain values that a connector satisfies. May import: internal/contracts and outcome/verifier.
package effectread

import (
	"context"
	"sort"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	outcomeverifier "github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// The three answers of find_effect, in the contract's words (INV-37).
const (
	Found  = "FOUND"
	Absent = "ABSENT_AUTHORITATIVE"
	NotYet = "NOT_YET_KNOWN"
)

// Source is what the verdict of a governed write reads: the target's own answer to find_effect, by idempotency key, with the read credential, as the class of the answer, the name of the id
// field of the entity and the rows the entity has. The connector of the capability implements it. It is never a state read.
type Source interface {
	EffectRows(ctx context.Context, tenant contracts.CommonV1TenantId, entity, ref, key string) (class, idField string, rows []map[string]any, err error)
}

// Reader serves one evidence entity to the verifier. FOUND is one record, ABSENT_AUTHORITATIVE is a complete empty page, and anything else (NOT_YET_KNOWN, silence, a refusal of the read) is an
// unavailable read, which the verifier retries on its budget and then reads as UNKNOWN: never an absence. An answer that does not fit the entity is malformed, and is not retried. It reads no
// state and holds no pack name (INV-14): the entity and the rows are the connector binding's data.
type Reader struct {
	Entity string
	Src    Source
}

var _ outcomeverifier.TargetReader = Reader{}

// FindRecords asks for the effect under the key of the receipt: the key of a by-key read, the hint of a by-subject read, for the subject the verification names.
func (r Reader) FindRecords(ctx context.Context, q outcomeverifier.TargetQuery) (outcomeverifier.TargetPage, error) {
	key := q.IdempotencyKey
	if key == "" {
		key = q.KeyHint
	}
	if r.Src == nil || key == "" || q.Of.SubjectRef == "" || q.Of.PrincipalID == "" || q.TenantID == "" {
		return outcomeverifier.TargetPage{}, &outcomeverifier.ReadError{Kind: outcomeverifier.ReadRefused}
	}
	class, idField, rows, err := r.Src.EffectRows(ctx, contracts.CommonV1TenantId(q.TenantID), r.Entity, q.Of.SubjectRef, key)
	switch {
	case err != nil:
		return outcomeverifier.TargetPage{}, &outcomeverifier.ReadError{Kind: outcomeverifier.ReadMalformed}
	case (class == Found && len(rows) == 0) || (class == Absent && len(rows) != 0): // the class and the rows contradict each other: never read as an absence (INV-19)
		return outcomeverifier.TargetPage{}, &outcomeverifier.ReadError{Kind: outcomeverifier.ReadMalformed}
	case class == Absent:
		return outcomeverifier.TargetPage{Items: []outcomeverifier.TargetRecord{}, Complete: true}, nil
	case class != Found:
		return outcomeverifier.TargetPage{}, &outcomeverifier.ReadError{Kind: outcomeverifier.ReadUnavailable}
	}
	items := make([]outcomeverifier.TargetRecord, 0, len(rows))
	for _, row := range rows {
		rec, ok := record(idField, row, q, key)
		if !ok {
			return outcomeverifier.TargetPage{}, &outcomeverifier.ReadError{Kind: outcomeverifier.ReadMalformed}
		}
		items = append(items, rec)
	}
	return outcomeverifier.TargetPage{Items: items, Complete: true}, nil
}

// record is one row as a record of the verification's principal and subject, under the key. Every field of the row but its id and its status is an attribute, as text; a row that holds a value
// that is not text is malformed.
func record(idField string, row map[string]any, q outcomeverifier.TargetQuery, key string) (outcomeverifier.TargetRecord, bool) {
	rec := outcomeverifier.TargetRecord{TenantID: q.TenantID, PrincipalID: q.Of.PrincipalID, IdempotencyKey: key, SubjectRef: q.Of.SubjectRef, Attributes: map[string]string{}}
	names := make([]string, 0, len(row))
	for name := range row {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		text, ok := row[name].(string)
		if !ok {
			return outcomeverifier.TargetRecord{}, false
		}
		switch name {
		case idField:
			rec.ID = text
		case "status":
			rec.Status = text
		default:
			rec.Attributes[name] = text
		}
	}
	return rec, rec.ID != ""
}

// StubSource is a source that knows nothing yet: every answer is NOT_YET_KNOWN. It is the stand-in of the tests that need a source and no answer.
type StubSource struct{}

// EffectRows answers NOT_YET_KNOWN.
func (StubSource) EffectRows(context.Context, contracts.CommonV1TenantId, string, string, string) (class, idField string, rows []map[string]any, err error) {
	return NotYet, "id", nil, nil
}
