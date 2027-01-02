package accounts

import (
	"context"
	"fmt"
	"unicode/utf8"
)

// SignOut ends the one session the token names. An unknown, ended or other-origin token is ErrRefused, as for Session.
func (s *Service) SignOut(ctx context.Context, token string, origin Origin) error {
	rec, err := s.live(ctx, token, origin)
	if err != nil {
		return err
	}
	if err := s.d.Sessions.Revoke(ctx, rec.ID); err != nil {
		return fmt.Errorf("accounts: revoke: %w", err)
	}
	return nil
}

// Invite lets an administrator invite one address into their own workspace with the roles they choose. The workspace is the session's, never a caller's (INV-12). It returns
// nothing the caller could use to learn whether the address has an account: the link goes to the address by the mailer only.
func (s *Service) Invite(ctx context.Context, token string, origin Origin, email string, roles []Role) (RecoveryReply, error) {
	if s.d.Invites == nil || email == "" || utf8.RuneCountInString(email) > s.d.Settings.MaxEmailLength || len(roles) == 0 || len(roles) > 4 {
		return RecoveryReply{}, ErrRefused
	}
	seen := map[Role]bool{}
	for _, r := range roles {
		if !validRole(r) || seen[r] {
			return RecoveryReply{}, ErrRefused
		}
		seen[r] = true
	}
	rec, err := s.live(ctx, token, origin)
	if err != nil {
		return RecoveryReply{}, err
	}
	isAdmin := false
	for _, r := range rec.Roles {
		isAdmin = isAdmin || r == RoleAdministrator
	}
	if !isAdmin {
		return RecoveryReply{}, ErrRefused
	}
	link, err := s.token()
	if err != nil {
		return RecoveryReply{}, err
	}
	invite := InviteRecord{TokenHash: hashToken(link), WorkspaceID: rec.WorkspaceID, Email: email, Roles: roles, ExpiresAt: s.d.Clock.Now().Add(s.d.Settings.InviteLifetime)}
	if err := s.d.Invites.PutInvite(ctx, invite); err != nil {
		return RecoveryReply{}, fmt.Errorf("accounts: invite: %w", err)
	}
	if err := s.d.Mailer.QueueInvite(ctx, InviteMessage{Email: email, Token: link}); err != nil {
		s.d.MailFailed("")
	}
	return RecoveryReply{}, nil
}

// AcceptInvite makes the account an invitation is for. A password outside the length limits is refused before the invitation is used up; an unknown, used or expired invitation is
// ErrRefused; an address that already has an account is ErrRefused too (the invitation is then spent: the person uses recovery).
func (s *Service) AcceptInvite(ctx context.Context, token, password string) error {
	if s.d.Invites == nil {
		return ErrRefused
	}
	if n := utf8.RuneCountInString(password); n < s.d.Settings.MinPasswordLength || n > s.d.Settings.MaxPasswordLength {
		return ErrPasswordLength
	}
	if s.breached(password) {
		return ErrPasswordBreached
	}
	rec, found, err := s.d.Invites.TakeInvite(ctx, hashToken(token))
	if err != nil {
		return fmt.Errorf("accounts: invite: %w", err)
	}
	if !found || !s.d.Clock.Now().Before(rec.ExpiresAt) {
		return ErrRefused
	}
	hash, err := s.d.Hasher.Hash(password)
	if err != nil {
		return fmt.Errorf("accounts: hasher: %w", err)
	}
	id, err := s.d.IDs.ID("acc")
	if err != nil {
		return fmt.Errorf("accounts: id: %w", err)
	}
	a := Account{ID: id, WorkspaceID: rec.WorkspaceID, Email: rec.Email, PasswordHash: hash, Roles: rec.Roles, Verified: true}
	if err := s.d.Accounts.Create(ctx, a); err != nil {
		return ErrRefused
	}
	return nil
}

func validRole(r Role) bool {
	return r == RoleAdministrator || r == RoleOps || r == RoleApprover || r == RoleAudit
}
