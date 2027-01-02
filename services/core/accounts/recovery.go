package accounts

import (
	"context"
	"crypto/rand"
	"fmt"
	"math/big"
	"strings"
	"unicode/utf8"
)

// RequestRecovery starts a password recovery. The reply is the same for an address that has an account and one that has not, and so is the work: every request stores one
// reset record and queues one message, and for an address with no verified account both are decoys that can never be used and are never sent. The mailer only queues, so the
// mail service's speed does not show. A failure to store or queue is reported through MailFailed and never to the caller.
func (s *Service) RequestRecovery(ctx context.Context, email string) (RecoveryReply, error) {
	if email == "" || utf8.RuneCountInString(email) > s.d.Settings.MaxEmailLength {
		return RecoveryReply{}, nil
	}
	acc, found, err := s.d.Accounts.ByEmail(ctx, email)
	if err != nil {
		return RecoveryReply{}, fmt.Errorf("accounts: read: %w", err)
	}
	real := found && acc.Verified
	token, err := s.token()
	if err != nil {
		return RecoveryReply{}, err
	}
	accountID, to := "", ""
	if real {
		accountID, to = acc.ID, acc.Email
	}
	code, err := s.code()
	if err != nil {
		return RecoveryReply{}, err
	}
	rec := ResetRecord{TokenHash: hashToken(token), AccountID: accountID, ExpiresAt: s.d.Clock.Now().Add(s.d.Settings.RecoveryLifetime)}
	if err := s.d.Resets.PutReset(ctx, rec); err != nil {
		s.d.MailFailed(accountID)
		return RecoveryReply{}, nil
	}
	if real && s.d.Codes != nil {
		if err := s.d.Codes.PutCode(ctx, acc.ID, s.codeHash(acc.ID, code), s.d.Clock.Now().Add(s.d.Settings.RecoveryLifetime)); err != nil {
			s.d.MailFailed(accountID)
			return RecoveryReply{}, nil
		}
	}
	if err := s.d.Mailer.Queue(ctx, RecoveryMessage{Email: to, Token: token, Code: code, Decoy: !real}); err != nil {
		s.d.MailFailed(accountID)
	}
	return RecoveryReply{}, nil
}

// CompleteRecovery sets a new password with a recovery link. The link is single use and expires; a password outside the length limits is refused before the link is used. The
// new password, the end of every session and the reset of the failed attempts are one transaction, so a failure changes nothing.
func (s *Service) CompleteRecovery(ctx context.Context, token, newPassword string) error {
	if n := utf8.RuneCountInString(newPassword); n < s.d.Settings.MinPasswordLength || n > s.d.Settings.MaxPasswordLength {
		return ErrPasswordLength
	}
	if s.breached(newPassword) {
		return ErrPasswordBreached
	}
	rec, found, err := s.d.Resets.TakeReset(ctx, hashToken(token))
	if err != nil {
		return fmt.Errorf("accounts: reset: %w", err)
	}
	if !found || rec.AccountID == "" || !s.d.Clock.Now().Before(rec.ExpiresAt) {
		return ErrRefused
	}
	hash, err := s.d.Hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("accounts: hasher: %w", err)
	}
	if err := s.d.Accounts.ReplacePassword(ctx, rec.AccountID, hash); err != nil {
		return fmt.Errorf("accounts: password: %w", err)
	}
	return nil
}

// code is a uniform random number of CodeDigits digits, with leading zeros kept.
func (s *Service) code() (string, error) {
	max := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(s.d.Settings.CodeDigits)), nil)
	n, err := rand.Int(s.entropy, max)
	if err != nil {
		return "", fmt.Errorf("accounts: entropy: %w", err)
	}
	return fmt.Sprintf("%0*d", s.d.Settings.CodeDigits, n), nil
}

func (s *Service) codeHash(accountID, code string) string { return hashToken(accountID + ":" + code) }

// CompleteRecoveryByCode is CompleteRecovery for the emailed code. The address names the account, the code proves it, and a code allows CodeAttempts tries before it is burned
// (the right code after that is refused too). The answer is the same for an unknown address, a wrong, used, burned or expired code, and a malformed code.
func (s *Service) CompleteRecoveryByCode(ctx context.Context, email, code, newPassword string) error {
	if n := utf8.RuneCountInString(newPassword); n < s.d.Settings.MinPasswordLength || n > s.d.Settings.MaxPasswordLength {
		return ErrPasswordLength
	}
	if s.breached(newPassword) {
		return ErrPasswordBreached
	}
	if s.d.Codes == nil || email == "" || utf8.RuneCountInString(email) > s.d.Settings.MaxEmailLength {
		return ErrRefused
	}
	acc, found, err := s.d.Accounts.ByEmail(ctx, email)
	if err != nil {
		return fmt.Errorf("accounts: read: %w", err)
	}
	account := "_none"
	if found && acc.Verified {
		account = acc.ID
	}
	shaped := utf8.RuneCountInString(code) == s.d.Settings.CodeDigits && strings.Trim(code, "0123456789") == ""
	if !shaped {
		code = strings.Repeat("x", s.d.Settings.CodeDigits)
	}
	ok, err := s.d.Codes.VerifyCode(ctx, account, s.codeHash(account, code), s.d.Clock.Now(), s.d.Settings.CodeAttempts)
	if err != nil {
		return fmt.Errorf("accounts: code: %w", err)
	}
	if !ok || !shaped || account == "_none" {
		return ErrRefused
	}
	hash, err := s.d.Hasher.Hash(newPassword)
	if err != nil {
		return fmt.Errorf("accounts: hasher: %w", err)
	}
	if err := s.d.Accounts.ReplacePassword(ctx, acc.ID, hash); err != nil {
		return fmt.Errorf("accounts: password: %w", err)
	}
	return nil
}
