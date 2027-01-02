package totp

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"fmt"
	"io"
	"net/url"
	"time"
)

// ErrAlreadyEnrolled is Begin for an account whose second factor is already in force.
var ErrAlreadyEnrolled = errors.New("totp: the account already has a second factor")

// Vault keeps an account's secret. A staged secret is not in force; Confirm puts it in force. Secret and Spend are what Checker reads (Secrets and Used), so a Vault is both.
type Vault interface {
	Secrets
	Used
	// Stage stores a new secret that is not yet in force. It is false, and changes nothing, when a secret is already in force.
	Stage(ctx context.Context, accountID, secret string, at time.Time) (bool, error)
	Staged(ctx context.Context, accountID string) (secret string, ok bool, err error)
	// Confirm puts the staged secret in force and marks the account as enrolled, in one step.
	Confirm(ctx context.Context, accountID string) error
}

// EnrolConfig is what the provisioning URI says about the service. The issuer is shown in the person's authenticator app.
type EnrolConfig struct{ Issuer string }

// Enroller sets a second factor up: Begin makes a secret and Confirm checks one code from the person's app before the secret is in force.
type Enroller struct {
	cfg     Config
	gen     Generator
	vault   Vault
	issuer  string
	entropy io.Reader
	used    *Checker
}

// NewEnroller needs the same period and skew as the Checker, a generator, a vault and an issuer. entropy may be nil for crypto/rand.
func NewEnroller(cfg Config, g Generator, v Vault, ec EnrolConfig, entropy io.Reader) (*Enroller, error) {
	if ec.Issuer == "" {
		return nil, errors.New("totp: the issuer is required")
	}
	if entropy == nil {
		entropy = rand.Reader
	}
	c, err := New(cfg, g, v, v)
	if err != nil {
		return nil, err
	}
	return &Enroller{cfg: cfg, gen: g, vault: v, issuer: ec.Issuer, entropy: entropy, used: c}, nil
}

// Start is what a person's app needs: the secret (base32, for typing) and the otpauth URI (for a QR code). It is shown once and is never logged.
type Start struct {
	Secret string
	URI    string
}

// Begin stages a fresh 160-bit secret for the account. An account already enrolled is ErrAlreadyEnrolled.
func (e *Enroller) Begin(ctx context.Context, accountID, label string) (Start, error) {
	raw := make([]byte, 20)
	if _, err := io.ReadFull(e.entropy, raw); err != nil {
		return Start{}, fmt.Errorf("totp: entropy: %w", err)
	}
	secret := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
	ok, err := e.vault.Stage(ctx, accountID, secret, time.Time{})
	if err != nil {
		return Start{}, fmt.Errorf("totp: stage: %w", err)
	}
	if !ok {
		return Start{}, ErrAlreadyEnrolled
	}
	v := url.Values{}
	v.Set("secret", secret)
	v.Set("issuer", e.issuer)
	uri := "otpauth://totp/" + url.PathEscape(e.issuer) + ":" + url.PathEscape(label) + "?" + v.Encode()
	return Start{Secret: secret, URI: uri}, nil
}

// Confirm is true, and the secret is in force, when the code is right for the staged secret and a step inside the skew. The code is spent. A wrong code changes nothing.
func (e *Enroller) Confirm(ctx context.Context, accountID, code string, at time.Time) (bool, error) {
	secret, ok, err := e.vault.Staged(ctx, accountID)
	if err != nil {
		return false, fmt.Errorf("totp: staged: %w", err)
	}
	if !ok {
		return false, nil
	}
	counter, ok, err := e.used.match(secret, code, at)
	if err != nil || !ok {
		return false, err
	}
	first, err := e.vault.Spend(ctx, accountID, counter)
	if err != nil || !first {
		return false, err
	}
	if err := e.vault.Confirm(ctx, accountID); err != nil {
		return false, fmt.Errorf("totp: confirm: %w", err)
	}
	return true, nil
}
