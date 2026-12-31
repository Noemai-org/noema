// Package accountstest holds the test doubles of the accounts service: in-memory stores, a plain hasher, a fixed second factor
// and a signer under a throwaway key. Synthetic only (AGENT-25). Nothing here is a production implementation, and no non-test
// package imports it.
package accountstest

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Noemai-org/noema/services/core/accounts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
)

// Test values. The password and the code are synthetic.
const (
	Password   = "synthetic-password-one"
	SecondCode = "synthetic-code"
	Email      = "person@example.invalid"
	AccountID  = "acc_01JTESTACCOUNT000000000A"
	Workspace  = "ten_01JTESTWORKSPACE00000000A"
	ActionHash = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	OtherHash  = "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// Start is the simulated clock's first instant.
var Start = time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)

// Values are the settings a test injects. They are test inputs and never defaults (AGENT-16).
func Values() accounts.Settings {
	return accounts.Settings{
		SessionLifetime:   8 * time.Hour,
		ProofLifetime:     5 * time.Minute,
		RecoveryLifetime:  30 * time.Minute,
		LockoutDuration:   15 * time.Minute,
		LockoutThreshold:  3,
		MinPasswordLength: 12,
	}
}

// Hasher is a reversible stand-in for a password hasher. It counts its calls.
type Hasher struct {
	mu    sync.Mutex
	Calls int
}

func (h *Hasher) Hash(password string) (string, error) { return "plain$" + password, nil }

func (h *Hasher) Verify(hash, password string) (bool, error) {
	h.mu.Lock()
	h.Calls++
	h.mu.Unlock()
	return hash == "plain$"+password, nil
}

// Second accepts one fixed code for any enrolled account.
type Second struct{}

func (Second) Verify(_ context.Context, _ string, code string, _ time.Time) (bool, error) {
	return code == SecondCode, nil
}

// Mail records what would be sent. Fail makes every send fail.
type Mail struct {
	mu   sync.Mutex
	Sent []Sent
	Fail error
}

// Sent is one message the mailer was given.
type Sent struct{ Email, Token string }

func (m *Mail) SendRecovery(_ context.Context, email, token string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return m.Fail
	}
	m.Sent = append(m.Sent, Sent{email, token})
	return nil
}

// Store is every store port in memory.
type Store struct {
	mu       sync.Mutex
	Accounts map[string]accounts.Account
	failures map[string][]time.Time
	sessions map[string]accounts.SessionRecord
	spent    map[string]bool
	resets   map[string]accounts.ResetRecord
}

func NewStore() *Store {
	return &Store{Accounts: map[string]accounts.Account{}, failures: map[string][]time.Time{}, sessions: map[string]accounts.SessionRecord{}, spent: map[string]bool{}, resets: map[string]accounts.ResetRecord{}}
}

func (s *Store) ByEmail(_ context.Context, email string) (accounts.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range s.Accounts {
		if strings.EqualFold(a.Email, email) {
			return a, true, nil
		}
	}
	return accounts.Account{}, false, nil
}

func (s *Store) ByID(_ context.Context, id string) (accounts.Account, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.Accounts[id]
	return a, ok, nil
}

func (s *Store) SetPasswordHash(_ context.Context, id, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.Accounts[id]
	a.PasswordHash = hash
	s.Accounts[id] = a
	return nil
}

func (s *Store) Record(_ context.Context, id string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[id] = append(s.failures[id], at)
	return nil
}

func (s *Store) CountSince(_ context.Context, id string, since time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, at := range s.failures[id] {
		if !at.Before(since) {
			n++
		}
	}
	return n, nil
}

func (s *Store) Clear(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failures, id)
	return nil
}

func (s *Store) Put(_ context.Context, r accounts.SessionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[r.TokenHash] = r
	return nil
}

func (s *Store) ByTokenHash(_ context.Context, h string) (accounts.SessionRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.sessions[h]
	return r, ok, nil
}

func (s *Store) RevokeAll(_ context.Context, accountID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, r := range s.sessions {
		if r.AccountID == accountID {
			r.Revoked = true
			s.sessions[h] = r
		}
	}
	return nil
}

func (s *Store) Spend(_ context.Context, proofID string, _ time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.spent[proofID] {
		return false, nil
	}
	s.spent[proofID] = true
	return true, nil
}

func (s *Store) PutReset(_ context.Context, r accounts.ResetRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resets[r.TokenHash] = r
	return nil
}

func (s *Store) TakeReset(_ context.Context, tokenHash string) (accounts.ResetRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.resets[tokenHash]
	delete(s.resets, tokenHash)
	return r, ok, nil
}

// Signer signs under a throwaway key. KeyID is whatever the test sets, so a test can try a key that is not the accounts identity.
type Signer struct {
	ID  string
	key ed25519.PrivateKey
}

func (s Signer) KeyID() string     { return s.ID }
func (Signer) Algorithm() string   { return "ed25519" }
func (s Signer) Sign(msg []byte) (string, error) { return hex.EncodeToString(ed25519.Sign(s.key, msg)), nil }

// Kit is a ready service and the handles a test needs.
type Kit struct {
	Service *accounts.Service
	Clock   *clock.Manual
	Store   *Store
	Hasher  *Hasher
	Mail    *Mail
	Public  ed25519.PublicKey
	// MailFailed lists the accounts whose mail failed.
	MailFailed []string
}

// NewKit builds a service with one verified account that has a second factor enrolled, holding the roles ops and approver.
func NewKit(t testing.TB, keyID string) *Kit {
	t.Helper()
	k, err := Build(keyID)
	if err != nil {
		t.Fatalf("kit: %v", err)
	}
	return k
}

// Build is NewKit that returns the constructor's error, so a test can show that a wrong key ID is refused.
func Build(keyID string) (*Kit, error) {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	priv := ed25519.NewKeyFromSeed(seed)
	k := &Kit{Clock: clock.NewManual(Start), Store: NewStore(), Hasher: &Hasher{}, Mail: &Mail{}, Public: priv.Public().(ed25519.PublicKey)}
	hash, _ := k.Hasher.Hash(Password)
	k.Store.Accounts[AccountID] = accounts.Account{ID: AccountID, WorkspaceID: Workspace, Email: Email, PasswordHash: hash, Roles: []accounts.Role{accounts.RoleOps, accounts.RoleApprover}, Verified: true, SecondFactorEnrolled: true}
	svc, err := accounts.New(accounts.Deps{
		Settings: Values(), Clock: k.Clock, IDs: ids.New(k.Clock, nil), Accounts: k.Store, Failures: k.Store, Sessions: k.Store, Spent: k.Store, Resets: k.Store,
		Hasher: k.Hasher, Second: Second{}, Mailer: k.Mail, Signer: Signer{ID: keyID, key: priv}, ProofKeys: map[string]ed25519.PublicKey{keyID: k.Public},
		MailFailed: func(id string) { k.MailFailed = append(k.MailFailed, id) },
	})
	if err != nil {
		return nil, err
	}
	k.Service = svc
	return k, nil
}
