package accounts

import (
	"errors"
	"time"
)

// Settings are the Founder's values for accounts (design 15: lockout, code and session lifetimes, password rules). None has a default in code (AGENT-16): the zero
// Settings is refused, and a test or a deployment injects every field.
type Settings struct {
	// SessionLifetime is how long a session lasts from sign-in.
	SessionLifetime time.Duration
	// ProofLifetime is how long a fresh-sign-in proof is valid from the moment it is issued.
	ProofLifetime time.Duration
	// RecoveryLifetime is how long a recovery link is valid.
	RecoveryLifetime time.Duration
	// LockoutDuration is the window in which failures are counted and the time a locked account stays locked.
	LockoutDuration time.Duration
	// LockoutThreshold is the number of failures in that window that locks an account.
	LockoutThreshold int
	// MinPasswordLength is the fewest characters a new password may have.
	MinPasswordLength int
	// MaxPasswordLength is the most characters a password may have, so that a hash is never asked to work on unbounded input.
	MaxPasswordLength int
	// MaxEmailLength is the most characters an address may have, so that a lookup is never asked to work on unbounded input.
	MaxEmailLength int
	// InviteLifetime is how long an invitation link works.
	InviteLifetime time.Duration
	// SessionIdle ends a session that has not been used for this long. Every read of a live session writes its last-seen time, so the limit slides. SessionLifetime still ends it.
	SessionIdle time.Duration
	// MaxSessions is the most live sessions one account may hold. The next sign-in is refused with a choice of which to end; nothing is ended silently.
	MaxSessions int
	// OpenSignUp lets a stranger create a workspace without an invitation (OD-P-367). The zero value is closed. No open sign-up path is built yet: the flag is read by SignUpOpen.
	OpenSignUp bool
}

// Validate refuses a Settings with any field unset or not positive.
func (s Settings) Validate() error {
	switch {
	case s.SessionLifetime <= 0:
		return errors.New("accounts: SessionLifetime is a Founder value and has no default")
	case s.ProofLifetime <= 0:
		return errors.New("accounts: ProofLifetime is a Founder value and has no default")
	case s.RecoveryLifetime <= 0:
		return errors.New("accounts: RecoveryLifetime is a Founder value and has no default")
	case s.LockoutDuration <= 0:
		return errors.New("accounts: LockoutDuration is a Founder value and has no default")
	case s.LockoutThreshold <= 0:
		return errors.New("accounts: LockoutThreshold is a Founder value and has no default")
	case s.MinPasswordLength <= 0:
		return errors.New("accounts: MinPasswordLength is a Founder value and has no default")
	case s.MaxPasswordLength < s.MinPasswordLength:
		return errors.New("accounts: MaxPasswordLength is a Founder value, has no default and must not be below MinPasswordLength")
	case s.InviteLifetime <= 0:
		return errors.New("accounts: InviteLifetime is a Founder value and has no default")
	case s.SessionIdle <= 0:
		return errors.New("accounts: SessionIdle is a Founder value and has no default")
	case s.MaxSessions <= 0:
		return errors.New("accounts: MaxSessions is a Founder value and has no default")
	case s.MaxEmailLength <= 0:
		return errors.New("accounts: MaxEmailLength is a Founder value and has no default")
	}
	return nil
}
