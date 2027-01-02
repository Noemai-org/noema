package accounts

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
	"github.com/Noemai-org/noema/services/core/platform/clock"
	"github.com/Noemai-org/noema/services/core/platform/ids"
	"github.com/Noemai-org/noema/services/core/platform/signer"
)

var (
	accountsKeyID = regexp.MustCompile(`^accounts\.ed25519\.[1-9][0-9]{0,5}$`)
	actionHashRe  = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
)

// Deps is everything the service needs. Nothing is read from the environment.
type Deps struct {
	Settings Settings
	Clock    clock.Clock
	IDs      *ids.Generator
	Entropy  io.Reader // nil means crypto/rand
	Accounts AccountStore
	Failures FailureStore
	Sessions SessionStore
	Spent    SpentStore
	Resets   ResetStore
	// Invites is optional: without it no invitation can be made or accepted.
	Invites InviteStore
	// Operator is optional: without it no operator token is minted (R54).
	Operator *OperatorTokenConfig
	// Provisioner and SecondSetup are optional: without the first open sign-up refuses, and without the second no second factor can be set up.
	Provisioner WorkspaceProvisioner
	SecondSetup SecondFactorSetup
	// Codes is optional: without it no recovery code is made or accepted and only the link works.
	Codes  CodeStore
	Hasher PasswordHasher
	// Breached is optional: a local list of breached passwords. With none, no breached check is made.
	Breached  BreachList
	Second    SecondFactor
	Mailer    Mailer
	Signer    signer.Signer
	ProofKeys map[string]ed25519.PublicKey
	// MailFailed is called with the account ID when a recovery link could not be stored or sent. The caller of RequestRecovery never learns of it, because it would
	// tell a stranger that an account exists; operations learn of it here.
	MailFailed func(accountID string)
	// Event is told of what an operator should see and a caller must not: a session a person chose to end at the limit (kind session_ended) and a password hash that could not be
	// upgraded (rehash_failed). It is optional and never carries a secret.
	Event func(kind, accountID, detail string)
}

// Service is the accounts service.
type Service struct {
	d         Deps
	entropy   io.Reader
	dummyHash string
}

// New checks the dependencies and the settings. It refuses a signer that is not an accounts identity: Trust's key must never sign an accounts proof (BD-05).
func New(d Deps) (*Service, error) {
	if err := d.Settings.Validate(); err != nil {
		return nil, err
	}
	if d.Clock == nil || d.IDs == nil || d.Accounts == nil || d.Failures == nil || d.Sessions == nil || d.Spent == nil || d.Resets == nil ||
		d.Hasher == nil || d.Second == nil || d.Mailer == nil || d.Signer == nil || d.MailFailed == nil {
		return nil, errors.New("accounts: every dependency is required")
	}
	if !accountsKeyID.MatchString(d.Signer.KeyID()) || d.Signer.Algorithm() != "ed25519" {
		return nil, fmt.Errorf("accounts: the signer must be an accounts.ed25519.N identity, got %q", d.Signer.KeyID())
	}
	if _, ok := d.ProofKeys[d.Signer.KeyID()]; !ok {
		return nil, errors.New("accounts: the public key of the signer is required to verify proofs")
	}
	s := &Service{d: d, entropy: d.Entropy}
	if s.entropy == nil {
		s.entropy = rand.Reader
	}
	seed, err := s.token()
	if err != nil {
		return nil, err
	}
	if s.dummyHash, err = d.Hasher.Hash(seed); err != nil {
		return nil, fmt.Errorf("accounts: hasher: %w", err)
	}
	return s, nil
}

func (s *Service) token() (string, error) {
	var b [32]byte
	if _, err := io.ReadFull(s.entropy, b[:]); err != nil {
		return "", fmt.Errorf("accounts: entropy: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func stamp(t time.Time) contracts.CommonV2Timestamp {
	return contracts.CommonV2Timestamp(t.UTC().Format("2006-01-02T15:04:05Z"))
}

// authenticate checks a password and, for an enrolled account, a second-factor code, and counts the failure toward lockout. It does the same password work whether or
// not the account exists, and a locked account gets the same answer as a wrong password. It returns the methods that were proved.
func (s *Service) authenticate(ctx context.Context, acc Account, found bool, source, password, code string, now time.Time) ([]contracts.FreshSignInProofV1AuthMethodsItem, bool, error) {
	hash := s.dummyHash
	locked, delayed := false, false
	if found {
		hash = acc.PasswordHash
		last, n, err := s.d.Failures.Latest(ctx, acc.ID, source, now.Add(-s.d.Settings.LockoutDuration))
		if err != nil {
			return nil, false, fmt.Errorf("accounts: failures: %w", err)
		}
		locked = n >= s.d.Settings.LockoutThreshold
		if n > 0 && now.Sub(last) < s.delay(n) {
			locked, delayed = true, true
		}
	}
	passwordOK, err := s.d.Hasher.Verify(hash, password)
	if err != nil {
		return nil, false, fmt.Errorf("accounts: hasher: %w", err)
	}
	secondOK := true
	if found && acc.SecondFactorEnrolled {
		if secondOK, err = s.d.Second.Verify(ctx, acc.ID, code, now); err != nil {
			return nil, false, fmt.Errorf("accounts: second factor: %w", err)
		}
	}
	if !found || locked || !passwordOK || !secondOK || !acc.Verified {
		if found && !locked && !delayed {
			if err := s.d.Failures.Record(ctx, acc.ID, source, now); err != nil {
				return nil, false, fmt.Errorf("accounts: failures: %w", err)
			}
		}
		return nil, false, nil
	}
	methods := []contracts.FreshSignInProofV1AuthMethodsItem{contracts.FreshSignInProofV1AuthMethodsItemPassword}
	if acc.SecondFactorEnrolled {
		methods = append(methods, contracts.FreshSignInProofV1AuthMethodsItemSecondFactor)
	}
	return methods, true, nil
}

// SignUpOpen is whether a stranger may create a workspace without an invitation. It is the Founder's flag and closed when unset (OD-P-367).
func (s *Service) SignUpOpen() bool { return s.d.Settings.OpenSignUp }

// breached is true when a new password is on the local breached list.
func (s *Service) breached(password string) bool {
	return s.d.Breached != nil && s.d.Breached.Known(password)
}

// delay is the wait after n failures: DelayBase, doubled for each further failure, never past DelayCap. An attempt made inside it is refused as a wrong password is, is not counted
// as a failure and so does not lengthen the wait, and is refused even when its password is right.
func (s *Service) delay(n int) time.Duration {
	d := s.d.Settings.DelayBase
	for i := 1; i < n; i++ {
		d *= 2
		if d >= s.d.Settings.DelayCap {
			return s.d.Settings.DelayCap
		}
	}
	if d > s.d.Settings.DelayCap {
		return s.d.Settings.DelayCap
	}
	return d
}
