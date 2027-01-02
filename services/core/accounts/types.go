package accounts

import (
	"errors"
	"time"
)

// Origin is the one surface a session works on. A session from one origin is refused on every other (E18).
type Origin string

const (
	OriginConsole   Origin = "console"
	OriginDeveloper Origin = "developer"
	OriginWebsite   Origin = "website"
)

func (o Origin) valid() bool {
	return o == OriginConsole || o == OriginDeveloper || o == OriginWebsite
}

// Role is a role in a workspace: the contract's three console roles and administrator.
type Role string

const (
	RoleAdministrator Role = "administrator"
	RoleOps           Role = "ops"
	RoleApprover      Role = "approver"
	RoleAudit         Role = "audit"
)

// Account is one person of the enterprise's own team.
type Account struct {
	ID                   string
	WorkspaceID          string
	Email                string
	PasswordHash         string
	Roles                []Role
	Verified             bool
	SecondFactorEnrolled bool
}

// SessionRecord is what the session store keeps. It holds the hash of the token and never the token (INV-12).
type SessionRecord struct {
	ID           string
	AccountID    string
	WorkspaceID  string
	Roles        []Role
	Origin       Origin
	AuthTime     time.Time
	ExpiresAt    time.Time
	SecondFactor bool
	TokenHash    string
	Revoked      bool
	// LastSeen is the last time the session was read; zero means it has not been read since sign-in.
	LastSeen time.Time
}

// ResetRecord is a recovery link's record: the hash of its token, never the token.
type ResetRecord struct {
	TokenHash string
	AccountID string
	ExpiresAt time.Time
}

// RecoveryMessage is one recovery link handed to the mailer. A decoy is made for an address that has no verified account, so that the caller's request does the same
// work either way; the mailer's worker drops a decoy and never sends it.
type RecoveryMessage struct {
	Email string
	Token string
	// Code is the emailed code of the same request: the second way to prove the address. A decoy carries one of the same shape.
	Code  string
	Decoy bool
}

// InviteRecord is one invitation as stored: the hash of its link, the workspace it is for, the address and the roles the administrator chose.
type InviteRecord struct {
	TokenHash   string
	WorkspaceID string
	Email       string
	Roles       []Role
	ExpiresAt   time.Time
}

// InviteMessage is one invitation link handed to the mailer.
type InviteMessage struct {
	Email string
	Token string
}

// RecoveryReply is the one reply to a recovery request, the same for an address that has an account and one that has not. It carries nothing; the words are in the
// website's copy file.
type RecoveryReply struct{}

var (
	// ErrRefused is the one answer for sign-in, session and proof refusals. It never says which check failed, so it never says whether an address, an account or a
	// session exists (design 6).
	ErrRefused = errors.New("accounts: refused")
	// ErrSessionLimit is a sign-in that proved its credentials but would be the account's session beyond the limit. It is a *SessionLimitError: it carries the live sessions so that
	// the person can choose one to end. Nothing has been ended.
	ErrSessionLimit = errors.New("accounts: session limit reached")
	// ErrPasswordBreached is a new password that is on the local breached list. The link or invitation is not used up.
	ErrPasswordBreached = errors.New("accounts: password is on the breached list")
	// ErrPasswordLength is a new password shorter than MinPasswordLength or longer than MaxPasswordLength. The recovery link is not used up.
	ErrPasswordLength = errors.New("accounts: password length is not allowed")
)

// SessionLimitError is ErrSessionLimit with the sessions the person may choose to end.
type SessionLimitError struct{ Sessions []SessionRecord }

func (e *SessionLimitError) Error() string        { return ErrSessionLimit.Error() }
func (e *SessionLimitError) Is(target error) bool { return target == ErrSessionLimit }
