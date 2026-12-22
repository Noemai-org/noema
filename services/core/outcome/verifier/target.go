package verifier

import (
	"strconv"

	ip "github.com/Noemai-org/noema/services/core/internal/predicate"
)

// TargetRecord is the generic record Outcome reads from the target (OUT-07, N9; REQ-VER-001, REQ-VER-002; INV-14). The core fields are the ones every target record has: its identity, its tenant and
// principal, the idempotency key it was made under, the subject it is about, its status, the intent that created it and its epoch. Anything a target adds beyond them is an attribute whose name belongs to the pack and to the adapter that reads the target. The verifier names none of them: it passes each through to the predicate environment as an opaque reference, and a name the pack types differently is typed by the
// evidence descriptor when the predicate is compiled.
type TargetRecord struct {
	ID              string
	TenantID        string
	PrincipalID     string
	IdempotencyKey  string
	SubjectRef      string
	Status          string
	CreatedByIntent string
	Epoch           int64
	Attributes      map[string]string
}

// Equal reports whether two records are the same record in every field. No attributes and an empty set of attributes are the same.
func (t TargetRecord) Equal(o TargetRecord) bool {
	if t.ID != o.ID || t.TenantID != o.TenantID || t.PrincipalID != o.PrincipalID || t.IdempotencyKey != o.IdempotencyKey || t.SubjectRef != o.SubjectRef ||
		t.Status != o.Status || t.CreatedByIntent != o.CreatedByIntent || t.Epoch != o.Epoch || len(t.Attributes) != len(o.Attributes) {
		return false
	}
	for k, v := range t.Attributes {
		if ov, ok := o.Attributes[k]; !ok || ov != v {
			return false
		}
	}
	return true
}

// typedRow is the record as a row of the predicate environment, typed by the entity's descriptor: the core keys, then each declared attribute in its declared type. An attribute the descriptor
// does not declare is dropped; a declared one the record lacks is null (UNKNOWN). An attribute never replaces a core key. ok is false for drift: an unlisted status or enum value, or text that is not
// a number for an Integer field.
func typedRow(fields map[string]ip.Type, t TargetRecord) (ip.Row, bool) {
	row := make(ip.Row, len(fields))
	row["id"], row["subject"], row["status"] = ip.Ref(t.ID), ip.Ref(t.SubjectRef), ip.Enum(t.Status)
	row["created_by_intent"], row["epoch"] = ip.Ref(t.CreatedByIntent), ip.Int(t.Epoch)
	if st, ok := fields["status"]; ok && st.Kind == ip.KindEnum && !contains(st.Values, t.Status) {
		return nil, false
	}
	for name, typ := range fields {
		if _, core := row[name]; core {
			continue
		}
		raw, present := t.Attributes[name]
		if !present {
			continue
		}
		switch typ.Kind {
		case ip.KindReference:
			row[name] = ip.Ref(raw)
		case ip.KindString:
			row[name] = ip.Str(raw)
		case ip.KindEnum:
			if !contains(typ.Values, raw) {
				return nil, false
			}
			row[name] = ip.Enum(raw)
		case ip.KindInteger:
			n, err := strconv.Atoi(raw)
			if err != nil {
				return nil, false
			}
			row[name] = ip.Int(int64(n))
		default:
			return nil, false
		}
	}
	return row, true
}
