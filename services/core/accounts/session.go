package accounts

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/Noemai-org/noema/services/core/internal/contracts"
)

// SignInRequest is a sign-in. The origin is the surface the person is signing in on; it is fixed by the route, never by the body (INV-12).
type SignInRequest struct {
	Email    string
	Password string
	Code     string
	Origin   Origin
}

// Issued is a new session: the token goes to the browser once, in a cookie the page never reads, and the view is what every page may show.
type Issued struct {
	Token   string
	Session contracts.AccountSessionV1
}

// SignIn checks the password and the second factor and starts a session bound to one origin. Every refusal is ErrRefused.
func (s *Service) SignIn(ctx context.Context, r SignInRequest) (Issued, error) {
	if !r.Origin.valid() || !s.lengthsOK(r.Email, r.Password) {
		return Issued{}, ErrRefused
	}
	now := s.d.Clock.Now()
	acc, found, err := s.d.Accounts.ByEmail(ctx, r.Email)
	if err != nil {
		return Issued{}, fmt.Errorf("accounts: read: %w", err)
	}
	_, ok, err := s.authenticate(ctx, acc, found, r.Password, r.Code, now)
	if err != nil {
		return Issued{}, err
	}
	if !ok {
		return Issued{}, ErrRefused
	}
	if err := s.d.Failures.Clear(ctx, acc.ID); err != nil {
		return Issued{}, fmt.Errorf("accounts: failures: %w", err)
	}
	id, err := s.d.IDs.ID("ses")
	if err != nil {
		return Issued{}, fmt.Errorf("accounts: id: %w", err)
	}
	token, err := s.token()
	if err != nil {
		return Issued{}, err
	}
	rec := SessionRecord{ID: id, AccountID: acc.ID, WorkspaceID: acc.WorkspaceID, Roles: acc.Roles, Origin: r.Origin, AuthTime: now,
		ExpiresAt: now.Add(s.d.Settings.SessionLifetime), SecondFactor: acc.SecondFactorEnrolled, TokenHash: hashToken(token)}
	if err := s.d.Sessions.Put(ctx, rec); err != nil {
		return Issued{}, fmt.Errorf("accounts: session: %w", err)
	}
	return Issued{Token: token, Session: view(rec, now)}, nil
}

func view(r SessionRecord, now time.Time) contracts.AccountSessionV1 {
	roles := make([]contracts.AccountSessionV1RolesItem, len(r.Roles))
	for i, role := range r.Roles {
		roles[i] = contracts.AccountSessionV1RolesItem(role)
	}
	return contracts.AccountSessionV1{SchemaVersion: contracts.AccountSessionV1SchemaVersion10, SessionId: contracts.CommonV2SessionId(r.ID),
		AccountId: r.AccountID, WorkspaceId: contracts.CommonV2TenantId(r.WorkspaceID), Roles: roles, Origin: contracts.AccountSessionV1Origin(r.Origin),
		AuthTime: stamp(r.AuthTime), SecondFactor: r.SecondFactor, AsOf: stamp(now), SessionExpiresAt: stamp(r.ExpiresAt)}
}

// live returns the record of a session that is known, not revoked, not ended and issued for this origin. Anything else is ErrRefused (E18).
func (s *Service) live(ctx context.Context, token string, origin Origin) (SessionRecord, error) {
	if !origin.valid() || token == "" {
		return SessionRecord{}, ErrRefused
	}
	rec, found, err := s.d.Sessions.ByTokenHash(ctx, hashToken(token))
	if err != nil {
		return SessionRecord{}, fmt.Errorf("accounts: session: %w", err)
	}
	if !found || rec.Revoked || rec.Origin != origin || !s.d.Clock.Now().Before(rec.ExpiresAt) {
		return SessionRecord{}, ErrRefused
	}
	return rec, nil
}

// Session returns the view of a live session on its own origin and refuses everything else.
func (s *Service) Session(ctx context.Context, token string, origin Origin) (contracts.AccountSessionV1, error) {
	rec, err := s.live(ctx, token, origin)
	if err != nil {
		return contracts.AccountSessionV1{}, err
	}
	return view(rec, s.d.Clock.Now()), nil
}

// lengthsOK is false for an address or a password past the Founder's maximum. It is checked before any lookup or hashing.
func (s *Service) lengthsOK(email, password string) bool {
	return utf8.RuneCountInString(email) <= s.d.Settings.MaxEmailLength && utf8.RuneCountInString(password) <= s.d.Settings.MaxPasswordLength
}
