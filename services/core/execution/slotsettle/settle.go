package slotsettle

import (
	"context"
	"errors"
)

// Settle is not built yet (red commit): see settle_test.go.
func (s *Settler) Settle(ctx context.Context, correlationID string) (Result, error) {
	return Result{}, errors.New(errPrefix + "not built")
}
