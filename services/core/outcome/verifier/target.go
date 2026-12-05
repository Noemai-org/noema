package verifier

import ip "github.com/Noemai-org/noema/services/core/internal/predicate"

// TargetRecord is the generic record Outcome reads from the target (OUT-07, N9; REQ-VER-001, REQ-VER-002; INV-14). The core fields are the ones every target record has: its identity, its tenant and
// principal, the idempotency key it was made under, the subject it is about, its status, the intent that created it and its epoch. Anything a vertical adds, such as an owner queue, is an attribute
// whose name belongs to the pack. The verifier names none of them: it passes each through to the predicate environment as an opaque reference, and a name the pack types differently is typed by the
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

// ownerQueueAttribute is the attribute name the case system's owner queue takes. It is named here, beside the Case type it converts, and nowhere in the decision code.
const ownerQueueAttribute = "owner_queue"

// Target converts a case the case system reports. A case with no owner queue has no attribute for it.
func (c Case) Target() TargetRecord {
	t := TargetRecord{ID: c.CaseID, TenantID: c.TenantID, PrincipalID: c.PrincipalID, IdempotencyKey: c.IdempotencyKey, SubjectRef: c.TransactionRef, Status: c.Status, CreatedByIntent: c.CreatedByIntent, Epoch: c.Epoch}
	if c.OwnerQueue != "" {
		t.Attributes = map[string]string{ownerQueueAttribute: c.OwnerQueue}
	}
	return t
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

// Row is the record as a row of the predicate environment: the core keys, then each attribute as an opaque reference. An attribute never replaces a core key.
func (t TargetRecord) Row() ip.Row {
	row := make(ip.Row, 5+len(t.Attributes))
	for k, v := range t.Attributes {
		row[k] = ip.Ref(v)
	}
	row["id"], row["subject"], row["status"] = ip.Ref(t.ID), ip.Ref(t.SubjectRef), ip.Enum(t.Status)
	row["created_by_intent"], row["epoch"] = ip.Ref(t.CreatedByIntent), ip.Int(t.Epoch)
	return row
}
