package verifier

import ip "github.com/Noemai-org/noema/services/core/internal/predicate"

// TargetRecord is the generic record Outcome reads from the target (OUT-07, N9). Stub for the red head: the tests in target_test.go fail until the green commit.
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

// Target converts a Case. Stub.
func (c Case) Target() TargetRecord { return TargetRecord{} }

// Equal reports whether two records are the same record in every field. Stub.
func (t TargetRecord) Equal(o TargetRecord) bool { return false }

// Row is the record as a row of the predicate environment. Stub.
func (t TargetRecord) Row() ip.Row { return nil }
