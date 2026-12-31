package accounts

import (
	"context"
	"time"
)

// AccountStore reads accounts and writes a password hash. It is the only way the package reaches an account.
type AccountStore interface {
	ByEmail(ctx context.Context, email string) (Account, bool, error)
	ByID(ctx context.Context, id string) (Account, bool, error)
	SetPasswordHash(ctx context.Context, id, hash string) error
}

// FailureStore counts failed sign-ins for lockout.
type FailureStore interface {
	Record(ctx context.Context, accountID string, at time.Time) error
	CountSince(ctx context.Context, accountID string, since time.Time) (int, error)
	Clear(ctx context.Context, accountID string) error
}

// SessionStore keeps sessions by the hash of their token.
type SessionStore interface {
	Put(ctx context.Context, r SessionRecord) error
	ByTokenHash(ctx context.Context, tokenHash string) (SessionRecord, bool, error)
	RevokeAll(ctx context.Context, accountID string) error
}

// SpentStore makes a proof single use. Spend returns true only for the first call with an ID, and it must be atomic: a unique constraint, not a read then a write.
type SpentStore interface {
	Spend(ctx context.Context, proofID string, at time.Time) (first bool, err error)
}

// ResetStore keeps recovery links by the hash of their token. TakeReset returns a record once and removes it in the same step.
type ResetStore interface {
	PutReset(ctx context.Context, r ResetRecord) error
	TakeReset(ctx context.Context, tokenHash string) (ResetRecord, bool, error)
}

// PasswordHasher is the seam for the password library (OD-P-363 not decided; argon2id is the recommendation).
type PasswordHasher interface {
	Hash(password string) (string, error)
	Verify(hash, password string) (bool, error)
}

// SecondFactor checks a second-factor code for an enrolled account.
type SecondFactor interface {
	Verify(ctx context.Context, accountID, code string, at time.Time) (bool, error)
}

// Mailer delivers a recovery link. Email delivery is a new dependency and an [OPEN] entry; this is the interface it sits behind.
type Mailer interface {
	SendRecovery(ctx context.Context, email, token string) error
}
