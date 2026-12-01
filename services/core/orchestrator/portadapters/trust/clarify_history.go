package trustport

import (
	"context"
	"errors"
	"time"

	"github.com/Noemai-org/noema/services/core/record/chain"
	"github.com/Noemai-org/noema/services/core/trust/intake"
)

// ErrClarifyHistoryNotBuilt is the stub's answer.
var ErrClarifyHistoryNotBuilt = errors.New("trustport: the clarification history is not built")

// ClarifyHistoryConfig builds a ClarifyHistory.
type ClarifyHistoryConfig struct {
	Reads  func(tenantID string) chain.Queryer
	Expiry func(ctx context.Context, tenantID string) (time.Duration, error)
}

// ClarifyHistory implements intake.ClarificationFacts.
type ClarifyHistory struct{ c ClarifyHistoryConfig }

var _ intake.ClarificationFacts = (*ClarifyHistory)(nil)

// NewClarifyHistory returns a ClarifyHistory.
func NewClarifyHistory(c ClarifyHistoryConfig) *ClarifyHistory { return &ClarifyHistory{c: c} }

// Asked is the stub.
func (h *ClarifyHistory) Asked(context.Context, string, string, string) (int, error) {
	return 0, ErrClarifyHistoryNotBuilt
}

// SetVersion is the stub.
func (h *ClarifyHistory) SetVersion(context.Context, string, string, string) (int64, error) {
	return 0, ErrClarifyHistoryNotBuilt
}

// Expiry is the stub.
func (h *ClarifyHistory) Expiry(context.Context, string) (time.Duration, error) {
	return 0, ErrClarifyHistoryNotBuilt
}
