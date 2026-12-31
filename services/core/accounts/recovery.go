package accounts

import (
	"context"
	"fmt"
	"unicode/utf8"
)

// RequestRecovery starts a password recovery. The reply is the same for an address that has an account and one that has not, and the work the caller can see is the
// same. A link is made and sent only for a verified account. A failure to store or send it is reported through MailFailed and never to the caller.
func (s *Service) RequestRecovery(ctx context.Context, email string) (RecoveryReply, error) {
	acc, found, err := s.d.Accounts.ByEmail(ctx, email)
	if err != nil {
		return RecoveryReply{}, fmt.Errorf("accounts: read: %w", err)
	}
	if !found || !acc.Verified {
		return RecoveryReply{}, nil
	}
	token, err := s.token()
	if err != nil {
		return RecoveryReply{}, err
	}
	rec := ResetRecord{TokenHash: hashToken(token), AccountID: acc.ID, ExpiresAt: s.d.Clock.Now().Add(s.d.Settings.RecoveryLifetime)}
	if err := s.d.Resets.PutReset(ctx, rec); err != nil {
		s.d.MailFailed(acc.ID)
		return RecoveryReply{}, nil
	}
	if err := s.d.Mailer.SendRecovery(ctx, acc.Email, token); err != nil {
		s.d.MailFailed(acc.ID)
	}
	return RecoveryReply{}, nil
}

// CompleteRecovery sets a new password with a recovery link. The link is single use and expires; a password that is too short is refused before the link is used. A
// successful recovery ends every session of the account, clears its failed attempts and nothing else is kept.
func (s *Service) CompleteRecovery(ctx context.Context, token, newPassword string) error {
	if utf8.RuneCountInString(newPassword) < s.d.Settings.MinPasswordLength {
		return ErrWeakPassword
	}
	rec, found, err := s.d.Resets.TakeReset(ctx, hashToken(token))
	if err != nil {
		return fmt.Errorf("accounts: reset: %w", err)
	}
	if !found || !s.d.Clock.Now().Before(rec.ExpiresAt) {
		return ErrRefused
	}
	hash, err := s.d.Hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("accounts: hasher: %w", err)
	}
	if err := s.d.Accounts.SetPasswordHash(ctx, rec.AccountID, hash); err != nil {
		return fmt.Errorf("accounts: password: %w", err)
	}
	if err := s.d.Sessions.RevokeAll(ctx, rec.AccountID); err != nil {
		return fmt.Errorf("accounts: sessions: %w", err)
	}
	if err := s.d.Failures.Clear(ctx, rec.AccountID); err != nil {
		return fmt.Errorf("accounts: failures: %w", err)
	}
	return nil
}
