package accounts

import (
	"context"
	"time"
)

// AccountStore reads accounts and replaces a password. It is the only way the package reaches an account.
type AccountStore interface {
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	ByID(ctx context.Context, id string) (Account, bool, error)
	// ReplacePassword sets the hash, ends every session of the account and clears its failed attempts in one transaction: all three happen or none does.
	ReplacePassword(ctx context.Context, accountID, hash string) error
	// Create makes an account. An address already in use is an error.
	Create(ctx context.Context, a Account) error
	// UpgradeHash replaces a password hash with one of the current cost, only if the stored hash is still `from`. It ends no session and clears no failure.
	UpgradeHash(ctx context.Context, accountID, from, to string) error
}

// FailureStore counts failed sign-ins for the cooling-off, for one account and one source. The source is the hash of the caller's network source: the address itself is not stored.
type FailureStore interface {
	Record(ctx context.Context, accountID, source string, at time.Time) error
	CountSince(ctx context.Context, accountID, source string, since time.Time) (int, error)
	// Clear forgets the failures of one account from one source, after a sign-in from it succeeded.
	Clear(ctx context.Context, accountID, source string) error
}

// SessionStore keeps sessions by the hash of their token.
type SessionStore interface {
	Put(ctx context.Context, r SessionRecord) error
	ByTokenHash(ctx context.Context, tokenHash string) (SessionRecord, bool, error)
	// SessionByID reads a session by its ID. A proof is checked against it, so a proof does not outlive its session.
	SessionByID(ctx context.Context, sessionID string) (SessionRecord, bool, error)
	RevokeAll(ctx context.Context, accountID string) error
	// Revoke ends one session.
	Revoke(ctx context.Context, sessionID string) error
	// Touch writes a session's last-seen time.
	Touch(ctx context.Context, sessionID string, at time.Time) error
	// Live lists the account's sessions that are not revoked and not past their lifetime.
	Live(ctx context.Context, accountID string, now time.Time) ([]SessionRecord, error)
}

// SpentStore makes a proof single use. Spend returns true only for the first call with an ID, and it must be atomic: a unique constraint, not a read then a write.
type SpentStore interface {
	Spend(ctx context.Context, proofID, workspaceID string, at time.Time) (first bool, err error)
}

// ResetStore keeps recovery links by the hash of their token. TakeReset returns a record once and removes it in the same step.
type ResetStore interface {
	PutReset(ctx context.Context, r ResetRecord) error
	TakeReset(ctx context.Context, tokenHash string) (ResetRecord, bool, error)
}

// InviteStore keeps invitations by the hash of their link. TakeInvite uses the invitation up as it reads it.
type InviteStore interface {
	PutInvite(ctx context.Context, r InviteRecord) error
	TakeInvite(ctx context.Context, tokenHash string) (InviteRecord, bool, error)
}

// PasswordHasher is the seam for the password library (OD-P-363 not decided; argon2id is the recommendation).
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}

// Rehasher is optional on a PasswordHasher: it says a stored hash is of an older cost than the current one, so that it is replaced at the next successful sign-in.
type Rehasher interface {
	NeedsRehash(hash string) bool
}

// SecondFactor checks a second-factor code for an enrolled account.
type SecondFactor interface {
	Verify(ctx context.Context, accountID, code string, at time.Time) (bool, error)
}

// Mailer takes a recovery link for delivery. Queue must only write to an outbox and return: the delivery, and its latency, happen in a worker, so a caller's timing never
// depends on the mail service. Email delivery is a new dependency (OD-P-364); this is the interface it sits behind.
type Mailer interface {
	Queue(ctx context.Context, m RecoveryMessage) error
	QueueInvite(ctx context.Context, m InviteMessage) error
}
