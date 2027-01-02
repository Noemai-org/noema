// Test doubles of the accounts service: in-memory stores, a plain hasher, a fixed second factor and a signer under a throwaway key. They live in a _test file
// so that no production package can import them, and none builds the simulated clock (TEN-05). Synthetic only (AGENT-25).
package accounts_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"errors"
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

// values are the settings a test injects. They are test inputs and never defaults (AGENT-16).
func values() accounts.Settings {
	return accounts.Settings{
		SessionLifetime:   8 * time.Hour,
		ProofLifetime:     5 * time.Minute,
		RecoveryLifetime:  30 * time.Minute,
		InviteLifetime:    72 * time.Hour,
		LockoutDuration:   15 * time.Minute,
		LockoutThreshold:  3,
		MinPasswordLength: 12,
		MaxPasswordLength: 128,
		MaxEmailLength:    254,
		SessionIdle:       30 * time.Minute,
		MaxSessions:       2,
		CodeDigits:        8,
		CodeAttempts:      5,
		DelayBase:         time.Second,
		DelayCap:          30 * time.Second,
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

// Mail records what would be queued. Queued counts every message, decoys included; Sent holds the real ones. Fail makes every queue call fail.
type Mail struct {
	mu      sync.Mutex
	Queued  int
	Sent    []Sent
	Invites []Sent
	Fail    error
	// LastCode and LastDecoy are the code and the decoy flag of the latest message, decoys included.
	LastCode  string
	LastDecoy bool
}

// Sent is one real message the mailer was given.
type Sent struct{ Email, Token, Code string }

func (m *Mail) Queue(_ context.Context, msg accounts.RecoveryMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Fail != nil {
		return m.Fail
	}
	m.Queued++
	m.LastCode, m.LastDecoy = msg.Code, msg.Decoy
	if !msg.Decoy {
		m.Sent = append(m.Sent, Sent{msg.Email, msg.Token, msg.Code})
	}
	return nil
}

// Store is every store port in memory.
type Store struct {
	mu       sync.Mutex
	Accounts map[string]accounts.Account
	failures map[string][]time.Time
	codes    map[string]*codeRow
	sessions map[string]accounts.SessionRecord
	spent    map[string]bool
	resets   map[string]accounts.ResetRecord
	invites  map[string]accounts.InviteRecord
	// FailReplace makes ReplacePassword fail without changing anything. PutResets counts every reset record stored, decoys included.
	FailReplace error
	PutResets   int
}

func newStore() *Store {
	return &Store{Accounts: map[string]accounts.Account{}, failures: map[string][]time.Time{}, codes: map[string]*codeRow{}, sessions: map[string]accounts.SessionRecord{}, spent: map[string]bool{}, resets: map[string]accounts.ResetRecord{}, invites: map[string]accounts.InviteRecord{}}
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

// ReplacePassword sets the hash, ends every session and clears the failures in one step, or changes nothing when FailReplace is set.
func (s *Store) ReplacePassword(_ context.Context, id, hash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.FailReplace != nil {
		return s.FailReplace
	}
	a := s.Accounts[id]
	a.PasswordHash = hash
	s.Accounts[id] = a
	for h, r := range s.sessions {
		if r.AccountID == id {
			r.Revoked = true
			s.sessions[h] = r
		}
	}
	for k := range s.failures {
		if strings.HasPrefix(k, id+"|") {
			delete(s.failures, k)
		}
	}
	return nil
}

func (s *Store) Record(_ context.Context, id, source string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failures[id+"|"+source] = append(s.failures[id+"|"+source], at)
	return nil
}

func (s *Store) CountSince(_ context.Context, id, source string, since time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, at := range s.failures[id+"|"+source] {
		if !at.Before(since) {
			n++
		}
	}
	return n, nil
}

func (s *Store) Clear(_ context.Context, id, source string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.failures, id+"|"+source)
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

func (s *Store) SessionByID(_ context.Context, id string) (accounts.SessionRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.sessions {
		if r.ID == id {
			return r, true, nil
		}
	}
	return accounts.SessionRecord{}, false, nil
}

func (s *Store) Touch(_ context.Context, sessionID string, at time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, r := range s.sessions {
		if r.ID == sessionID {
			r.LastSeen = at
			s.sessions[h] = r
		}
	}
	return nil
}

func (s *Store) Live(_ context.Context, accountID string, now time.Time) ([]accounts.SessionRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []accounts.SessionRecord
	for _, r := range s.sessions {
		if r.AccountID == accountID && !r.Revoked && now.Before(r.ExpiresAt) {
			out = append(out, r)
		}
	}
	return out, nil
}

// UpgradeHash changes the hash only if it is still the one the caller read, and ends no session.
func (s *Store) UpgradeHash(_ context.Context, id, from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a, ok := s.Accounts[id]; ok && a.PasswordHash == from {
		a.PasswordHash = to
		s.Accounts[id] = a
	}
	return nil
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

func (s *Store) Spend(_ context.Context, proofID, _ string, _ time.Time) (bool, error) {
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
	s.PutResets++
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

func (s Signer) KeyID() string   { return s.ID }
func (Signer) Algorithm() string { return "ed25519" }
func (s Signer) Sign(_ context.Context, msg []byte) (string, error) {
	return hex.EncodeToString(ed25519.Sign(s.key, msg)), nil
}

// kit is a ready service and the handles a test needs.
type kit struct {
	Service *accounts.Service
	Clock   *clock.Manual
	Store   *Store
	Hasher  *Hasher
	Mail    *Mail
	Public  ed25519.PublicKey
	// MailFailed lists the accounts whose mail failed.
	MailFailed []string
}

// newKit builds a service with one verified account that has a second factor enrolled, holding the roles ops and approver.
func newKit(t testing.TB, keyID string) *kit {
	t.Helper()
	k, err := build(keyID)
	if err != nil {
		t.Fatalf("kit: %v", err)
	}
	return k
}

// build is newKit that returns the constructor's error, so a test can show that a wrong key ID is refused.
func build(keyID string) (*kit, error) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	k := &kit{Clock: clock.NewManual(Start), Store: newStore(), Hasher: &Hasher{}, Mail: &Mail{}, Public: priv.Public().(ed25519.PublicKey)}
	hash, _ := k.Hasher.Hash(Password)
	k.Store.Accounts[AccountID] = accounts.Account{ID: AccountID, WorkspaceID: Workspace, Email: Email, PasswordHash: hash, Roles: []accounts.Role{accounts.RoleOps, accounts.RoleApprover}, Verified: true, SecondFactorEnrolled: true}
	svc, err := accounts.New(accounts.Deps{
		Settings: values(), Clock: k.Clock, IDs: ids.New(k.Clock, nil), Accounts: k.Store, Failures: k.Store, Sessions: k.Store, Spent: k.Store, Resets: k.Store, Invites: k.Store, Codes: k.Store,
		Hasher: k.Hasher, Second: Second{}, Mailer: k.Mail, Signer: Signer{ID: keyID, key: priv}, ProofKeys: map[string]ed25519.PublicKey{keyID: k.Public},
		MailFailed: func(id string) { k.MailFailed = append(k.MailFailed, id) },
	})
	if err != nil {
		return nil, err
	}
	k.Service = svc
	return k, nil
}

func (s *Store) Create(_ context.Context, a accounts.Account) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.Accounts {
		if strings.EqualFold(o.Email, a.Email) {
			return errors.New("address in use")
		}
	}
	s.Accounts[a.ID] = a
	return nil
}

func (s *Store) Revoke(_ context.Context, sessionID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for h, r := range s.sessions {
		if r.ID == sessionID {
			r.Revoked = true
			s.sessions[h] = r
		}
	}
	return nil
}

func (s *Store) PutInvite(_ context.Context, r accounts.InviteRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.invites[r.TokenHash] = r
	return nil
}

func (s *Store) TakeInvite(_ context.Context, tokenHash string) (accounts.InviteRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.invites[tokenHash]
	delete(s.invites, tokenHash)
	return r, ok, nil
}

// Invites counts the messages the mailer was given for an invitation.
func (m *Mail) QueueInvite(_ context.Context, msg accounts.InviteMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Invites = append(m.Invites, Sent{msg.Email, msg.Token, ""})
	return nil
}

// PutCode, VerifyCode and Latest are the code and delay ports in memory.
func (s *Store) PutCode(_ context.Context, accountID, codeHash string, expires time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[accountID] = &codeRow{hash: codeHash, expires: expires}
	return nil
}

func (s *Store) VerifyCode(_ context.Context, accountID, codeHash string, now time.Time, maxAttempts int) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.codes[accountID]
	if !ok || !now.Before(r.expires) {
		delete(s.codes, accountID)
		return false, nil
	}
	if r.hash == codeHash {
		delete(s.codes, accountID)
		return true, nil
	}
	r.attempts++
	if r.attempts >= maxAttempts {
		delete(s.codes, accountID)
	}
	return false, nil
}

func (s *Store) Latest(_ context.Context, id, source string, since time.Time) (time.Time, int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var last time.Time
	n := 0
	for _, at := range s.failures[id+"|"+source] {
		if at.Before(since) {
			continue
		}
		n++
		if at.After(last) {
			last = at
		}
	}
	return last, n, nil
}

type codeRow struct {
	hash     string
	expires  time.Time
	attempts int
}

func (s *Store) SetRoles(_ context.Context, _, accountID string, roles []accounts.Role, _ time.Time) error {
	s.mu.Lock()
	a, ok := s.Accounts[accountID]
	if !ok {
		s.mu.Unlock()
		return errors.New("no such account")
	}
	a.Roles = roles
	s.Accounts[accountID] = a
	for h, r := range s.sessions {
		if r.AccountID == accountID {
			r.Revoked = true
			s.sessions[h] = r
		}
	}
	s.mu.Unlock()
	return nil
}
