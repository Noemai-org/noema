package totp

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts/totp/seal"
)

// Rows is the table of sealed secrets. It sees only what Seal produced: the sealed value and the ID of the key that sealed it.
type Rows interface {
	// PutSealed stores a staged secret. It is false, and changes nothing, when a secret is already in force.
	PutSealed(ctx context.Context, accountID, sealed, keyID string, at time.Time) (bool, error)
	GetSealed(ctx context.Context, accountID string) (sealed string, confirmed, found bool, err error)
	// ConfirmSealed puts the staged secret in force and marks the account as enrolled, in one transaction.
	ConfirmSealed(ctx context.Context, accountID string) error
	// SpendCounter is true only for the first use of an account's counter (a unique constraint decides).
	SpendCounter(ctx context.Context, accountID string, counter uint64) (bool, error)
}

// SealedVault is a Vault over Rows: every secret is sealed (R55) before it is written and opened only for the account it was sealed for.
type SealedVault struct {
	rows   Rows
	sealer *seal.Sealer
}

// NewSealedVault needs both parts.
func NewSealedVault(r Rows, s *seal.Sealer) (*SealedVault, error) {
	if r == nil || s == nil {
		return nil, errors.New("totp: rows and a sealer are required")
	}
	return &SealedVault{rows: r, sealer: s}, nil
}

// Stage seals and stores a secret that is not yet in force.
func (v *SealedVault) Stage(ctx context.Context, accountID, secret string, at time.Time) (bool, error) {
	sealed, keyID, err := v.sealer.Seal(secret, accountID)
	if err != nil {
		return false, err
	}
	return v.rows.PutSealed(ctx, accountID, sealed, keyID, at)
}

func (v *SealedVault) open(ctx context.Context, accountID string, wantConfirmed bool) (string, bool, error) {
	sealed, confirmed, found, err := v.rows.GetSealed(ctx, accountID)
	if err != nil {
		return "", false, fmt.Errorf("totp: read: %w", err)
	}
	if !found || confirmed != wantConfirmed {
		return "", false, nil
	}
	secret, err := v.sealer.Open(sealed, accountID)
	if err != nil {
		return "", false, err
	}
	return secret, true, nil
}

// Secret is the secret in force, for sign-in.
func (v *SealedVault) Secret(ctx context.Context, accountID string) (string, bool, error) {
	return v.open(ctx, accountID, true)
}

// Staged is the secret waiting for its first code.
func (v *SealedVault) Staged(ctx context.Context, accountID string) (string, bool, error) {
	return v.open(ctx, accountID, false)
}

// Confirm puts the staged secret in force.
func (v *SealedVault) Confirm(ctx context.Context, accountID string) error {
	return v.rows.ConfirmSealed(ctx, accountID)
}

// Spend makes a code single use.
func (v *SealedVault) Spend(ctx context.Context, accountID string, counter uint64) (bool, error) {
	return v.rows.SpendCounter(ctx, accountID, counter)
}
