package store

import (
	"context"

	"github.com/Noemai-org/noema/services/core/outcome/verifier"
)

// RaiseStoredReceiptInvalid is a STUB for the red commit: it writes nothing.
func (s *Store) RaiseStoredReceiptInvalid(ctx context.Context, r verifier.Receipt) error { return nil }
